package core

import "testing"

func TestParseNativeAsmLinesWithLocMapping(t *testing.T) {
	asm := `.file 1 "main.c"
.loc 1 3 0
movl $1, %eax
.Ltmp0:
ret`

	lines := ParseAsmLines("c-gcc", asm)
	if len(lines) != 5 {
		t.Fatalf("expected 5 lines, got %d", len(lines))
	}

	if lines[2].Kind != "instruction" {
		t.Fatalf("expected instruction kind, got %q", lines[2].Kind)
	}
	if lines[2].Source == nil || lines[2].Source.Line != 3 {
		t.Fatalf("expected instruction to map to source line 3, got %#v", lines[2].Source)
	}

	if lines[3].Kind != "label" {
		t.Fatalf("expected label kind, got %q", lines[3].Kind)
	}
	if lines[3].Source == nil || lines[3].Source.Line != 3 {
		t.Fatalf("expected label to inherit source line 3, got %#v", lines[3].Source)
	}
}

func TestParseJVMLinesWithLineNumberTable(t *testing.T) {
	bytecode := `public class Main {
  public Main();
    Code:
       0: aload_0
       1: invokespecial #1
       4: return
    LineNumberTable:
      line 1: 0

  public static void main(java.lang.String[]);
    Code:
       0: iconst_1
       1: istore_1
       2: return
    LineNumberTable:
      line 12: 0
      line 13: 1
}`

	lines := ParseAsmLines("kotlin", bytecode)
	if len(lines) == 0 {
		t.Fatal("expected parsed lines, got none")
	}

	var found12 bool
	var found13 bool
	for _, line := range lines {
		if line.Kind != "bytecode" || line.Source == nil {
			continue
		}
		if line.Source.Line == 12 {
			found12 = true
		}
		if line.Source.Line == 13 {
			found13 = true
		}
	}

	if !found12 || !found13 {
		t.Fatalf("expected to find mapped bytecode lines 12 and 13 (found12=%v found13=%v)", found12, found13)
	}
}

func TestExtractLastQuoted(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		// DWARF4: single path
		{`"main.c"`, "main.c"},
		{`"/tmp/src/main.c"`, "/tmp/src/main.c"},
		// DWARF5: directory + filename
		{`"/" "/tmp/src/main.mm" md5 0xabc123`, "/tmp/src/main.mm"},
		{`"/usr/include/c++/12/bits" "basic_string.h"`, "basic_string.h"},
		// DWARF5 with md5
		{`"/usr/include" "stdio.h" md5 0xb5a90985555f47bfb88eff5a8f0f5b72`, "stdio.h"},
		// No quotes fallback
		{`main.c`, "main.c"},
	}
	for _, tc := range tests {
		got := extractLastQuoted(tc.input)
		if got != tc.want {
			t.Errorf("extractLastQuoted(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestParseNativeAsmLinesDWARF5FileDirective(t *testing.T) {
	// Simulates clang DWARF5 output where .file 0 has dir + filename
	asm := "\t.file\t\"main.mm\"\n" +
		"\t.file\t0 \"/\" \"/tmp/src/main.mm\" md5 0xabc123\n" +
		"\t.file\t1 \"/usr/include/c++/12/bits\" \"basic_string.h\"\n" +
		"\t.loc\t0 10 0\n" +
		"\tpushq\t%rbp\n" +
		"\t.loc\t0 11 5\n" +
		"\tmovq\t%rsp, %rbp\n" +
		"\t.loc\t1 42 0\n" +
		"\tcallq\tsomefunc\n"

	lines := ParseAsmLines("objcpp-clang-18", asm)

	// Find instructions mapped to source
	var mainMapped, libMapped int
	for _, line := range lines {
		if line.Source == nil {
			continue
		}
		if line.Source.File == "/tmp/src/main.mm" {
			mainMapped++
		}
		if line.Source.File == "basic_string.h" {
			libMapped++
		}
	}

	if mainMapped == 0 {
		t.Fatal("expected instructions mapped to /tmp/src/main.mm but found none")
	}
	if libMapped == 0 {
		t.Fatal("expected instructions mapped to basic_string.h but found none")
	}
}
