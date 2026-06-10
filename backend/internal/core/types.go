package core

type CompileRequest struct {
	Language string   `json:"language"`
	Code     string   `json:"code"`
	Options  []string `json:"options,omitempty"`
	Mode     string   `json:"mode"`
}

func (r *CompileRequest) Normalize() {
	if r.Mode == "" {
		r.Mode = "asm"
	}
}

type CompileResponse struct {
	Success    bool             `json:"success"`
	ExitCode   int              `json:"exitCode"`
	DurationMs int64            `json:"durationMs"`
	Asm        string           `json:"asm,omitempty"`
	AsmLines   []AsmLine        `json:"asmLines,omitempty"`
	Stdout     string           `json:"stdout,omitempty"`
	Stderr     string           `json:"stderr,omitempty"`
	Timings    map[string]int64 `json:"timings,omitempty"`
	Cached     bool             `json:"cached"`
}

type AsmSourceRef struct {
	Line int    `json:"line"`
	File string `json:"file,omitempty"`
}

type AsmLine struct {
	Text   string        `json:"text"`
	Kind   string        `json:"kind,omitempty"`
	Source *AsmSourceRef `json:"source,omitempty"`
}

type CompilerInfo struct {
	ID             string   `json:"id"`
	Label          string   `json:"label"`
	Modes          []string `json:"modes"`
	Example        string   `json:"example"`
	EditorLanguage string   `json:"editorLanguage"`
	AsmLanguage    string   `json:"asmLanguage"`
}
