package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"fake_godbolt/backend/internal/core"
)

var (
	cache            *core.Cache
	shortlinks       *core.RedisShortLinkStore
	shortlinkTTLDays int
	shortlinkCfg     core.RedisShortLinkConfig
	shortlinkMu      sync.Mutex
)

func main() {
	workerURL := env("WORKER_URL", "http://worker:8081/compile")
	timeout := time.Duration(mustInt(env("REQUEST_TIMEOUT_MS", "30000"), 30000)) * time.Millisecond
	cache = core.NewCache(mustInt(env("CACHE_MAX_SIZE", "512"), 512), time.Duration(mustInt(env("CACHE_TTL_MINUTES", "30"), 30))*time.Minute)

	shortlinkTTLDays = mustInt(env("SHORTLINK_TTL_DAYS", "30"), 30)
	if shortlinkTTLDays <= 0 {
		shortlinkTTLDays = 30
	}

	shortlinkCfg = core.RedisShortLinkConfig{
		Addr:            env("REDIS_ADDR", "redis:6379"),
		Password:        env("REDIS_PASSWORD", ""),
		DB:              mustInt(env("REDIS_DB", "0"), 0),
		TTL:             time.Duration(shortlinkTTLDays) * 24 * time.Hour,
		MinIDLength:     mustInt(env("SHORTLINK_ID_MIN_LENGTH", "6"), 6),
		MaxIDLength:     mustInt(env("SHORTLINK_ID_MAX_LENGTH", "16"), 16),
		MaxCodeBytes:    mustInt(env("SHORTLINK_MAX_CODE_BYTES", "1048576"), 1048576),
		MaxPayloadBytes: mustInt(env("SHORTLINK_MAX_PAYLOAD_BYTES", "10485760"), 10485760),
	}

	if _, err := ensureShortlinkStore(); err != nil {
		log.Printf("shortlink store unavailable: %v", err)
	}
	defer closeShortlinkStore()

	mux := http.NewServeMux()
	mux.HandleFunc("OPTIONS /", func(w http.ResponseWriter, _ *http.Request) { setCORS(w); w.WriteHeader(204) })
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { wJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /compilers", func(w http.ResponseWriter, _ *http.Request) { wJSON(w, 200, core.CompilerInfos()) })
	mux.HandleFunc("POST /shortlink", handleCreateShortlink)
	mux.HandleFunc("GET /shortlink/{id}", handleGetShortlink)

	mux.HandleFunc("POST /compile", func(w http.ResponseWriter, r *http.Request) {
		var req core.CompileRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			wJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		req.Normalize()
		if req.Language == "" || req.Code == "" {
			wJSON(w, 400, map[string]string{"error": "language and code required"})
			return
		}

		key := core.CacheKey(req.Language, req.Code, req.Mode, req.Options)
		if hit := cache.Get(key); hit != nil {
			var resp core.CompileResponse
			_ = json.Unmarshal(hit, &resp)
			resp.Cached = true
			w.Header().Set("X-Cache", "HIT")
			wJSON(w, 200, resp)
			return
		}

		body, _ := json.Marshal(req)
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		hreq, _ := http.NewRequestWithContext(ctx, "POST", workerURL, bytes.NewReader(body))
		hreq.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(hreq)
		if err != nil {
			wJSON(w, 502, map[string]string{"error": "worker unavailable"})
			return
		}
		defer resp.Body.Close()
		payload, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == 200 {
			var check core.CompileResponse
			if json.Unmarshal(payload, &check) == nil && check.Success {
				cache.Put(key, payload)
			}
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Cache", "MISS")
		w.WriteHeader(resp.StatusCode)
		w.Write(payload)
	})

	log.Printf("compile-api :8080 → %s", workerURL)
	log.Fatal(http.ListenAndServe(":8080", corsWrap(mux)))
}

func handleCreateShortlink(w http.ResponseWriter, r *http.Request) {
	store, err := ensureShortlinkStore()
	if err != nil {
		log.Printf("shortlink store unavailable: %v", err)
		wJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "shortlink service unavailable"})
		return
	}

	var state core.ShareState
	if err := json.NewDecoder(r.Body).Decode(&state); err != nil {
		wJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	id, err := store.Create(r.Context(), state)
	if err != nil {
		switch {
		case errors.Is(err, core.ErrShareStateInvalid):
			wJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, core.ErrShareStateTooLarge):
			wJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "share payload too large"})
		case errors.Is(err, core.ErrShortlinkIDExhausted):
			wJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unable to allocate shortlink"})
		default:
			log.Printf("shortlink create failed: %v", err)
			wJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create shortlink"})
		}
		return
	}

	wJSON(w, http.StatusOK, map[string]any{
		"id":            id,
		"expiresInDays": shortlinkTTLDays,
	})
}

func handleGetShortlink(w http.ResponseWriter, r *http.Request) {
	store, err := ensureShortlinkStore()
	if err != nil {
		log.Printf("shortlink store unavailable: %v", err)
		wJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "shortlink service unavailable"})
		return
	}

	id := r.PathValue("id")
	state, err := store.Get(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, core.ErrShortlinkNotFound):
			wJSON(w, http.StatusNotFound, map[string]string{"error": "shortlink not found"})
		default:
			log.Printf("shortlink lookup failed: id=%s err=%v", id, err)
			wJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load shortlink"})
		}
		return
	}

	wJSON(w, http.StatusOK, state)
}

func corsWrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { setCORS(w); h.ServeHTTP(w, r) })
}

func ensureShortlinkStore() (*core.RedisShortLinkStore, error) {
	shortlinkMu.Lock()
	defer shortlinkMu.Unlock()

	if shortlinks != nil {
		return shortlinks, nil
	}

	store, err := core.NewRedisShortLinkStore(shortlinkCfg)
	if err != nil {
		return nil, err
	}

	shortlinks = store
	log.Printf("shortlink store enabled (ttl=%d days)", shortlinkTTLDays)
	return shortlinks, nil
}

func closeShortlinkStore() {
	shortlinkMu.Lock()
	defer shortlinkMu.Unlock()

	if shortlinks == nil {
		return
	}

	if err := shortlinks.Close(); err != nil {
		log.Printf("shortlink store close failed: %v", err)
	}
	shortlinks = nil
}

func setCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func mustInt(s string, d int) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		return d
	}
	return v
}

func wJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
