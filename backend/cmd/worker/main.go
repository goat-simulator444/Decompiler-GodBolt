package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"fake_godbolt/backend/internal/core"
)

var (
	compilers                    map[string]core.Spec
	cpu, mem, pidsLimit, tmpSize string
	timeoutMs                    int
)

func main() {
	imageConfig := imageConfigFromEnv()
	if len(os.Args) > 1 && os.Args[1] == "--print-images" {
		for _, image := range core.CompilerImages(imageConfig) {
			fmt.Println(image)
		}
		return
	}

	cpu = env("COMPILE_CPU", "1")
	mem = env("COMPILE_MEMORY", "512m")
	timeoutMs = mustInt(env("COMPILE_TIMEOUT_MS", "15000"), 15000)
	pidsLimit = env("COMPILE_PIDS_LIMIT", "64")
	tmpSize = env("COMPILE_TMP_SIZE", "128m")

	compilers = core.Compilers(imageConfig)

	for _, image := range core.CompilerImages(imageConfig) {
		if err := ensureImage(image); err != nil {
			log.Fatalf("image %s: %v", image, err)
		}
		log.Printf("ready image: %s", image)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { wJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("POST /compile", handleCompile)
	log.Printf("compiler-worker :8081")
	log.Fatal(http.ListenAndServe(":8081", mux))
}

func handleCompile(w http.ResponseWriter, r *http.Request) {
	var req core.CompileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		wJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	req.Normalize()

	spec, ok := compilers[req.Language]
	if !ok {
		wJSON(w, 400, map[string]string{"error": "unsupported language"})
		return
	}

	if req.Mode == "exec" && spec.ExecCmd == nil {
		wJSON(w, 400, map[string]string{"error": "execution not supported for this language"})
		return
	}

	if req.Code == "" || (req.Mode != "asm" && req.Mode != "exec") {
		wJSON(w, 400, map[string]string{"error": "code and valid mode required"})
		return
	}

	start := time.Now()
	resp := sandbox(r.Context(), req, spec)
	resp.DurationMs = time.Since(start).Milliseconds()
	log.Printf("compile language=%s mode=%s success=%t exit=%d duration_ms=%d docker_run_ms=%d parse_ms=%d",
		req.Language,
		req.Mode,
		resp.Success,
		resp.ExitCode,
		resp.DurationMs,
		resp.Timings["dockerRunMs"],
		resp.Timings["parseMs"],
	)
	wJSON(w, 200, resp)
}

func sandbox(parent context.Context, req core.CompileRequest, spec core.Spec) core.CompileResponse {
	var shellCmd string
	if req.Mode == "asm" {
		shellCmd = spec.AsmCmd(spec.FileName, req.Options)
	} else {
		shellCmd = spec.ExecCmd(spec.FileName, req.Options)
	}

	fileSizeUlimit := "fsize=10485760:10485760"

	b64 := base64.StdEncoding.EncodeToString([]byte(req.Code))
	script := fmt.Sprintf("mkdir -p /tmp/src && cd /tmp/src && echo '%s' | base64 -d > %s && %s", b64, spec.FileName, shellCmd)

	ctx, cancel := context.WithTimeout(parent, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "run", "--rm",
		"--network", "none",
		"--read-only",
		"--tmpfs", fmt.Sprintf("/tmp:rw,exec,nosuid,size=%s", tmpSize),
		"--tmpfs", "/root:rw,nosuid,size=32m",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges:true",
		"--cpus", cpu,
		"--memory", mem, "--memory-swap", mem,
		"--pids-limit", pidsLimit,
		"--ulimit", "nofile=256:256",
		"--ulimit", "nproc=128:128",
		"--ulimit", fileSizeUlimit,
		spec.Image, "sh", "-c", script,
	)

	var outB, errB strings.Builder
	cmd.Stdout = &outB
	cmd.Stderr = &errB
	runStart := time.Now()
	err := cmd.Run()
	dockerRunMs := time.Since(runStart).Milliseconds()

	if ctx.Err() == context.DeadlineExceeded {
		return core.CompileResponse{
			Success:  false,
			ExitCode: 124,
			Stderr:   "timed out",
			Timings: map[string]int64{
				"dockerRunMs": dockerRunMs,
			},
		}
	}

	ec := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			ec = ee.ExitCode()
		} else {
			ec = 1
		}
	}

	resp := core.CompileResponse{
		ExitCode: ec,
		Success:  ec == 0,
		Timings: map[string]int64{
			"dockerRunMs": dockerRunMs,
			"parseMs":     0,
		},
	}
	if req.Mode == "asm" {
		parseStart := time.Now()
		resp.Asm = outB.String()
		resp.AsmLines = core.ParseAsmLines(req.Language, resp.Asm)
		resp.Timings["parseMs"] = time.Since(parseStart).Milliseconds()
		if errB.Len() > 0 {
			resp.Stderr = errB.String()
		}
	} else {
		resp.Stdout = outB.String()
		resp.Stderr = errB.String()
	}
	return resp
}

func ensureImage(image string) error {
	if exec.Command("docker", "image", "inspect", image).Run() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "pull", image).CombinedOutput()
	if err != nil {
		return fmt.Errorf("pull %s: %s — %w", image, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func imageConfigFromEnv() core.ImageConfig {
	return core.ImageConfig{
		Swift:    env("SWIFT_IMAGE", "swift:5.10"),
		Kotlin:   env("KOTLIN_IMAGE", "danysk/kotlin:1.9.21"),
		Java:     env("JAVA_IMAGE", "eclipse-temurin:21-jdk"),
		CGCC:     env("C_GCC_IMAGE", "gcc:13"),
		CClang:   env("C_CLANG_IMAGE", "silkeh/clang:18"),
		CppGCC:   env("CPP_GCC_IMAGE", "gcc:13"),
		CppClang: env("CPP_CLANG_IMAGE", "silkeh/clang:18"),
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func mustInt(s string, d int) int {
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	return d
}

func wJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
