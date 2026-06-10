package core

import (
	"bytes"
	"io"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	// Matches DWARF4: .file 1 "path/file.c"  AND  DWARF5: .file 0 "/" "/tmp/src/main.mm" md5 ...
	// We capture the file-id and parse the last quoted filename in the handler below.
	nativeFileDirectiveRe = regexp.MustCompile(`^\s*\.file\s+(\d+)\s+(.+)`)
	nativeLocDirectiveRe  = regexp.MustCompile(`^\s*\.loc\s+(\d+)\s+(\d+)`)
	nativeLabelRe         = regexp.MustCompile(`^\s*([A-Za-z_.$][A-Za-z0-9_.$@]*):\s*(?:[#;].*)?$`)
	nativeDirectiveRe     = regexp.MustCompile(`^\s*\.[A-Za-z][A-Za-z0-9_.]*`)

	jvmInstructionRe = regexp.MustCompile(`^\s*(\d+):\s+(.+)$`)
	jvmLineTableRe   = regexp.MustCompile(`^\s*line\s+(\d+):\s*(\d+)\s*$`)
)

type jvmInstruction struct {
	lineIndex int
	offset    int
	method    int
}

type jvmLineTableEntry struct {
	offset int
	line   int
}

func ParseAsmLines(language, output string) []AsmLine {
	language = strings.TrimSpace(language)
	if strings.HasPrefix(language, "cpp-") || strings.HasPrefix(language, "objcpp-") {
		output = demangleCPP(output)
	}
	if language == "swift" {
		output = demangleSwift(output)
	}
	if language == "kotlin" || strings.HasPrefix(language, "android-java") {
		return parseJVMLines(output)
	}
	return parseNativeAsmLines(output)
}

func demangleCPP(output string) string {
	if strings.TrimSpace(output) == "" {
		return output
	}

	cmd := exec.Command("c++filt", "-n")
	cmd.Stdin = strings.NewReader(output)
	cmd.Stderr = io.Discard

	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return output
	}
	if out.Len() == 0 {
		return output
	}
	return out.String()
}

func demangleSwift(output string) string {
	if strings.TrimSpace(output) == "" {
		return output
	}

	// Try swift-demangle --simplified first, then swift demangle --simplified
	for _, args := range [][]string{
		{"swift-demangle", "--simplified"},
		{"swift", "demangle", "--simplified"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Stdin = strings.NewReader(output)
		cmd.Stderr = io.Discard

		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil {
			continue
		}
		if out.Len() > 0 {
			return out.String()
		}
	}
	return output
}

func parseNativeAsmLines(output string) []AsmLine {
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	fileByID := map[string]string{}
	currentFileID := ""
	currentLine := 0

	out := make([]AsmLine, 0, len(lines))
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		kind := classifyNativeAsmKind(trimmed)

		if m := nativeFileDirectiveRe.FindStringSubmatch(raw); len(m) == 3 {
			fileByID[m[1]] = extractLastQuoted(m[2])
		}
		if m := nativeLocDirectiveRe.FindStringSubmatch(raw); len(m) == 3 {
			currentFileID = m[1]
			if lineNum, err := strconv.Atoi(m[2]); err == nil {
				currentLine = lineNum
			}
		}

		line := AsmLine{
			Text: raw,
			Kind: kind,
		}
		if (kind == "instruction" || kind == "label") && currentLine > 0 {
			line.Source = &AsmSourceRef{Line: currentLine}
			if fileName := fileByID[currentFileID]; fileName != "" {
				line.Source.File = fileName
			}
		}

		out = append(out, line)
	}

	return out
}

func classifyNativeAsmKind(trimmed string) string {
	if trimmed == "" {
		return "blank"
	}
	if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "//") {
		return "comment"
	}
	if nativeLabelRe.MatchString(trimmed) {
		return "label"
	}
	if nativeDirectiveRe.MatchString(trimmed) {
		return "directive"
	}
	return "instruction"
}

// extractLastQuoted returns the content of the last double-quoted string in s.
// For DWARF4:  `"path/file.c"` → "path/file.c"
// For DWARF5:  `"/" "/tmp/src/main.mm" md5 0xabc...` → "/tmp/src/main.mm"
// Falls back to the trimmed input if no quotes are found.
func extractLastQuoted(s string) string {
	last := ""
	for rest := s; ; {
		start := strings.IndexByte(rest, '"')
		if start < 0 {
			break
		}
		end := strings.IndexByte(rest[start+1:], '"')
		if end < 0 {
			break
		}
		last = rest[start+1 : start+1+end]
		rest = rest[start+1+end+1:]
	}
	if last != "" {
		return last
	}
	return strings.TrimSpace(s)
}

func parseJVMLines(output string) []AsmLine {
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	out := make([]AsmLine, 0, len(lines))
	instructions := make([]jvmInstruction, 0, len(lines)/4)
	lineTables := map[int][]jvmLineTableEntry{}

	methodIndex := -1
	inLineTable := false

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if isJVMMethodSignature(trimmed) {
			methodIndex++
			inLineTable = false
		}

		line := AsmLine{
			Text: raw,
			Kind: classifyJVMKind(trimmed),
		}

		if m := jvmInstructionRe.FindStringSubmatch(raw); len(m) == 3 {
			offset, err := strconv.Atoi(m[1])
			if err == nil {
				instructions = append(instructions, jvmInstruction{
					lineIndex: len(out),
					offset:    offset,
					method:    methodIndex,
				})
			}
		}

		if strings.EqualFold(trimmed, "LineNumberTable:") {
			inLineTable = true
		} else if inLineTable {
			if m := jvmLineTableRe.FindStringSubmatch(raw); len(m) == 3 {
				srcLine, srcErr := strconv.Atoi(m[1])
				offset, offErr := strconv.Atoi(m[2])
				if srcErr == nil && offErr == nil {
					lineTables[methodIndex] = append(lineTables[methodIndex], jvmLineTableEntry{offset: offset, line: srcLine})
				}
			} else if trimmed != "" && !strings.HasPrefix(trimmed, "line ") {
				inLineTable = false
			}
		}

		out = append(out, line)
	}

	for method, entries := range lineTables {
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].offset < entries[j].offset
		})
		lineTables[method] = entries
	}

	for _, inst := range instructions {
		srcLine := findJVMSrcLine(lineTables[inst.method], inst.offset)
		if srcLine > 0 {
			out[inst.lineIndex].Source = &AsmSourceRef{Line: srcLine}
		}
	}

	return out
}

func isJVMMethodSignature(trimmed string) bool {
	if trimmed == "" || !strings.HasSuffix(trimmed, ");") {
		return false
	}
	if strings.Contains(trimmed, ":") {
		return false
	}
	return strings.Contains(trimmed, "(")
}

func classifyJVMKind(trimmed string) string {
	if trimmed == "" {
		return "blank"
	}
	if strings.HasPrefix(trimmed, "//") {
		return "comment"
	}
	if jvmInstructionRe.MatchString(trimmed) {
		return "bytecode"
	}
	if strings.HasSuffix(trimmed, ":") || strings.Contains(trimmed, "Table:") {
		return "metadata"
	}
	return "metadata"
}

func findJVMSrcLine(entries []jvmLineTableEntry, offset int) int {
	if len(entries) == 0 {
		return 0
	}
	best := 0
	for _, entry := range entries {
		if entry.offset <= offset {
			best = entry.line
			continue
		}
		break
	}
	return best
}
