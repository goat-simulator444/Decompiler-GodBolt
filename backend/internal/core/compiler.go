package core

import (
	"fmt"
	"strings"
)

type Spec struct {
	Image    string
	FileName string
	AsmCmd   func(string, []string) string
	ExecCmd  func(string, []string) string
}

type ImageConfig struct {
	Swift    string
	Kotlin   string
	Java     string
	CGCC     string
	CClang   string
	CppGCC   string
	CppClang string
}

type compilerDef struct {
	ID             string
	Label          string
	Modes          []string
	Example        string
	EditorLanguage string
	AsmLanguage    string
	Image          func(ImageConfig) string
	FileName       string
	AsmCmd         func(string, []string) string
	ExecCmd        func(string, []string) string
}

var compilerCatalog = []compilerDef{
	{
		ID:             "swift",
		Label:          "Swift 5.10",
		Modes:          []string{"asm", "exec"},
		Example:        "func greet(_ name: String) -> String {\n    return \"Hello, \\(name)!\"\n}\nprint(greet(\"Godbolt\"))",
		EditorLanguage: "swift",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return c.Swift },
		FileName:       "main.swift",
		AsmCmd: func(f string, o []string) string {
			return fmt.Sprintf("swiftc%s -g -emit-assembly -o - %s 2>&1", fl(o), f)
		},
		ExecCmd: func(f string, o []string) string {
			return fmt.Sprintf("swiftc%s %s -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", fl(o), f)
		},
	},
	{
		ID:             "kotlin",
		Label:          "Kotlin 2.1.10",
		Modes:          []string{"asm", "exec"},
		Example:        "fun greet(name: String): String = \"Hello, $name!\"\n\nfun main() {\n    println(greet(\"Godbolt\"))\n}",
		EditorLanguage: "kotlin",
		AsmLanguage:    "java",
		Image:          func(c ImageConfig) string { return c.Kotlin },
		FileName:       "Main.kt",
		AsmCmd: func(f string, o []string) string {
			return fmt.Sprintf("kotlinc%s %s -d /tmp/out.jar 2>&1 && (javap -c -l -p -cp /tmp/out.jar MainKt 2>/dev/null || for c in $(jar tf /tmp/out.jar | grep '\\.class$' | sed 's/.class$//' | head -n 24); do echo \"=== $c ===\"; javap -c -l -p -cp /tmp/out.jar \"$c\"; done)", fl(o), f)
		},
		ExecCmd: func(f string, o []string) string {
			return fmt.Sprintf("kotlinc%s %s -d /tmp/out.jar >&2 || exit $?; exec kotlin -classpath /tmp/out.jar MainKt", fl(o), f)
		},
	},
	{
		ID:             "android-java",
		Label:          "Android Java (JDK 21)",
		Modes:          []string{"asm", "exec"},
		Example:        "class Main {\n    static String greet(String name) {\n        return \"Hello, \" + name + \"!\";\n    }\n    public static void main(String[] args) {\n        System.out.println(greet(\"Godbolt\"));\n    }\n}",
		EditorLanguage: "java",
		AsmLanguage:    "java",
		Image:          func(c ImageConfig) string { return c.Java },
		FileName:       "Main.java",
		AsmCmd: func(f string, o []string) string {
			return fmt.Sprintf("javac%s -g %s 2>&1 && javap -c -l -p Main", fl(o), f)
		},
		ExecCmd: func(f string, o []string) string {
			return fmt.Sprintf("javac%s %s >&2 || exit $?; exec java -cp . Main", fl(o), f)
		},
	},
	{
		ID:             "c-gcc",
		Label:          "C (gcc)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return c.CGCC },
		FileName:       "main.c",
		AsmCmd: func(f string, o []string) string {
			return fmt.Sprintf("gcc%s -g -S -fverbose-asm -o - %s 2>&1", fl(o), f)
		},
		ExecCmd: func(f string, o []string) string {
			return fmt.Sprintf("gcc%s %s -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", fl(o), f)
		},
	},
	{
		ID:             "c-clang",
		Label:          "C (clang)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return c.CClang },
		FileName:       "main.c",
		AsmCmd: func(f string, o []string) string {
			return fmt.Sprintf("clang%s -g -S -fverbose-asm -o - %s 2>&1", fl(o), f)
		},
		ExecCmd: func(f string, o []string) string {
			return fmt.Sprintf("clang%s %s -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", fl(o), f)
		},
	},
	// PRUNED: gcc 10/11 commented out to save disk space (~3.5 GB)
	/*
	{
		ID:             "c-gcc-10",
		Label:          "C (gcc 10)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:10" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("gcc"),
		ExecCmd:        cExecCmdWith("gcc"),
	},
	{
		ID:             "c-gcc-11",
		Label:          "C (gcc 11)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:11" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("gcc"),
		ExecCmd:        cExecCmdWith("gcc"),
	},
	*/
	{
		ID:             "c-gcc-12",
		Label:          "C (gcc 12)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:12" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("gcc"),
		ExecCmd:        cExecCmdWith("gcc"),
	},
	{
		ID:             "c-gcc-13",
		Label:          "C (gcc 13)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:13" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("gcc"),
		ExecCmd:        cExecCmdWith("gcc"),
	},
	{
		ID:             "c-gcc-14",
		Label:          "C (gcc 14)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:14" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("gcc"),
		ExecCmd:        cExecCmdWith("gcc"),
	},
	// PRUNED: clang 14/15 commented out to save disk space (~3.1 GB)
	/*
	{
		ID:             "c-clang-14",
		Label:          "C (clang 14)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:14" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("clang"),
		ExecCmd:        cExecCmdWith("clang"),
	},
	{
		ID:             "c-clang-15",
		Label:          "C (clang 15)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:15" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("clang"),
		ExecCmd:        cExecCmdWith("clang"),
	},
	*/
	{
		ID:             "c-clang-16",
		Label:          "C (clang 16)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:16" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("clang"),
		ExecCmd:        cExecCmdWith("clang"),
	},
	{
		ID:             "c-clang-17",
		Label:          "C (clang 17)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:17" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("clang"),
		ExecCmd:        cExecCmdWith("clang"),
	},
	{
		ID:             "c-clang-18",
		Label:          "C (clang 18)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\nint square(int x) { return x * x; }\n\nint main(void) {\n    printf(\"%d\\n\", square(7));\n    return 0;\n}",
		EditorLanguage: "c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:18" },
		FileName:       "main.c",
		AsmCmd:         cAsmCmdWith("clang"),
		ExecCmd:        cExecCmdWith("clang"),
	},
	{
		ID:             "cpp-g++",
		Label:          "C++ (g++)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return c.CppGCC },
		FileName:       "main.cpp",
		AsmCmd: func(f string, o []string) string {
			return fmt.Sprintf("g++%s -g -S -fverbose-asm -o - %s 2>&1 | (c++filt -n 2>/dev/null || llvm-cxxfilt -n 2>/dev/null || cat)", fl(o), f)
		},
		ExecCmd: func(f string, o []string) string {
			return fmt.Sprintf("g++%s %s -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", fl(o), f)
		},
	},
	{
		ID:             "cpp-clang",
		Label:          "C++ (clang++)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return c.CppClang },
		FileName:       "main.cpp",
		AsmCmd: func(f string, o []string) string {
			return fmt.Sprintf("clang++%s -g -S -fverbose-asm -o - %s 2>&1 | (c++filt -n 2>/dev/null || llvm-cxxfilt -n 2>/dev/null || cat)", fl(o), f)
		},
		ExecCmd: func(f string, o []string) string {
			return fmt.Sprintf("clang++%s %s -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", fl(o), f)
		},
	},
	// PRUNED: g++ 10/11 commented out to save disk space
	/*
	{
		ID:             "cpp-gcc-10",
		Label:          "C++ (g++ 10)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:10" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("g++"),
		ExecCmd:        cppExecCmdWith("g++"),
	},
	{
		ID:             "cpp-gcc-11",
		Label:          "C++ (g++ 11)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:11" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("g++"),
		ExecCmd:        cppExecCmdWith("g++"),
	},
	*/
	{
		ID:             "cpp-gcc-12",
		Label:          "C++ (g++ 12)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:12" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("g++"),
		ExecCmd:        cppExecCmdWith("g++"),
	},
	{
		ID:             "cpp-gcc-13",
		Label:          "C++ (g++ 13)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:13" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("g++"),
		ExecCmd:        cppExecCmdWith("g++"),
	},
	{
		ID:             "cpp-gcc-14",
		Label:          "C++ (g++ 14)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "gcc:14" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("g++"),
		ExecCmd:        cppExecCmdWith("g++"),
	},
	// PRUNED: clang++ 14/15 commented out to save disk space
	/*
	{
		ID:             "cpp-clang-14",
		Label:          "C++ (clang++ 14)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:14" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("clang++"),
		ExecCmd:        cppExecCmdWith("clang++"),
	},
	{
		ID:             "cpp-clang-15",
		Label:          "C++ (clang++ 15)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:15" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("clang++"),
		ExecCmd:        cppExecCmdWith("clang++"),
	},
	*/
	{
		ID:             "cpp-clang-16",
		Label:          "C++ (clang++ 16)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:16" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("clang++"),
		ExecCmd:        cppExecCmdWith("clang++"),
	},
	{
		ID:             "cpp-clang-17",
		Label:          "C++ (clang++ 17)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:17" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("clang++"),
		ExecCmd:        cppExecCmdWith("clang++"),
	},
	{
		ID:             "cpp-clang-18",
		Label:          "C++ (clang++ 18)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint fib(int n) {\n    if (n < 2) return n;\n    return fib(n - 1) + fib(n - 2);\n}\n\nint main() {\n    std::cout << fib(10) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:18" },
		FileName:       "main.cpp",
		AsmCmd:         cppAsmCmdWith("clang++"),
		ExecCmd:        cppExecCmdWith("clang++"),
	},
	{
		ID:             "cpp-g++-20",
		Label:          "C++ 20 (g++)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n#include <concepts>\n\ntemplate<std::integral T>\nT add(T a, T b) { return a + b; }\n\nint main() {\n    std::cout << add(10, 20) << \"\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return c.CppGCC },
		FileName:       "main.cpp",
		AsmCmd: func(f string, o []string) string {
			return fmt.Sprintf("g++ -std=c++20%s -g -S -fverbose-asm -o - %s 2>&1 | (c++filt -n 2>/dev/null || llvm-cxxfilt -n 2>/dev/null || cat)", fl(o), f)
		},
		ExecCmd: func(f string, o []string) string {
			return fmt.Sprintf("g++ -std=c++20%s %s -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", fl(o), f)
		},
	},
	{
		ID:             "cpp-g++-23",
		Label:          "C++ 23 (g++)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <iostream>\n\nint main() {\n    std::cout << \"Hello from C++23!\\n\";\n}",
		EditorLanguage: "cpp",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return c.CppGCC },
		FileName:       "main.cpp",
		AsmCmd: func(f string, o []string) string {
			return fmt.Sprintf("g++ -std=c++23%s -g -S -fverbose-asm -o - %s 2>&1 | (c++filt -n 2>/dev/null || llvm-cxxfilt -n 2>/dev/null || cat)", fl(o), f)
		},
		ExecCmd: func(f string, o []string) string {
			return fmt.Sprintf("g++ -std=c++23%s %s -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", fl(o), f)
		},
	},
	// PRUNED: JDK 17 commented out to save disk space (~0.6 GB) — JDK 21 is current LTS
	/*
	{
		ID:             "android-java-17",
		Label:          "Java (JDK 17)",
		Modes:          []string{"asm", "exec"},
		Example:        "class Main {\n    static String greet(String name) {\n        return \"Hello, \" + name + \"!\";\n    }\n    public static void main(String[] args) {\n        System.out.println(greet(\"Godbolt\"));\n    }\n}",
		EditorLanguage: "java",
		AsmLanguage:    "java",
		Image:          func(c ImageConfig) string { return "eclipse-temurin:17-jdk" },
		FileName:       "Main.java",
		AsmCmd:         javaAsmCmd,
		ExecCmd:        javaExecCmd,
	},
	*/
	{
		ID:             "android-java-23",
		Label:          "Java (JDK 23)",
		Modes:          []string{"asm", "exec"},
		Example:        "class Main {\n    static String greet(String name) {\n        return \"Hello, \" + name + \"!\";\n    }\n    public static void main(String[] args) {\n        System.out.println(greet(\"Godbolt\"));\n    }\n}",
		EditorLanguage: "java",
		AsmLanguage:    "java",
		Image:          func(c ImageConfig) string { return "eclipse-temurin:23-jdk" },
		FileName:       "Main.java",
		AsmCmd:         javaAsmCmd,
		ExecCmd:        javaExecCmd,
	},
	{
		ID:             "objc-clang-17",
		Label:          "Objective-C (clang 17)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\n__attribute__((objc_root_class))\n@interface Greeter\n+ (const char *)greet:(const char *)name;\n@end\n\n@implementation Greeter\n+ (const char *)greet:(const char *)name {\n    static char buf[128];\n    snprintf(buf, sizeof(buf), \"Hello, %s!\", name);\n    return buf;\n}\n@end\n\nint main(void) {\n    printf(\"%s\\n\", [Greeter greet:\"Godbolt\"]);\n    return 0;\n}",
		EditorLanguage: "objective-c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:17" },
		FileName:       "main.m",
		AsmCmd:         objcAsmCmdWith("clang"),
		ExecCmd:        objcExecCmdWith("clang"),
	},
	{
		ID:             "objc-clang-18",
		Label:          "Objective-C (clang 18)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <stdio.h>\n\n__attribute__((objc_root_class))\n@interface Greeter\n+ (const char *)greet:(const char *)name;\n@end\n\n@implementation Greeter\n+ (const char *)greet:(const char *)name {\n    static char buf[128];\n    snprintf(buf, sizeof(buf), \"Hello, %s!\", name);\n    return buf;\n}\n@end\n\nint main(void) {\n    printf(\"%s\\n\", [Greeter greet:\"Godbolt\"]);\n    return 0;\n}",
		EditorLanguage: "objective-c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:18" },
		FileName:       "main.m",
		AsmCmd:         objcAsmCmdWith("clang"),
		ExecCmd:        objcExecCmdWith("clang"),
	},
	{
		ID:             "objcpp-clang-17",
		Label:          "Objective-C++ (clang 17)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <cstdio>\n#include <string>\n\n__attribute__((objc_root_class))\n@interface Greeter\n+ (std::string)greet:(const std::string &)name;\n@end\n\n@implementation Greeter\n+ (std::string)greet:(const std::string &)name {\n    return \"Hello, \" + name + \"!\";\n}\n@end\n\nint main() {\n    std::string msg = [Greeter greet:\"Godbolt\"];\n    std::printf(\"%s\\n\", msg.c_str());\n    return 0;\n}",
		EditorLanguage: "objective-c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:17" },
		FileName:       "main.mm",
		AsmCmd:         objcppAsmCmdWith("clang++"),
		ExecCmd:        objcppExecCmdWith("clang++"),
	},
	{
		ID:             "objcpp-clang-18",
		Label:          "Objective-C++ (clang 18)",
		Modes:          []string{"asm", "exec"},
		Example:        "#include <cstdio>\n#include <string>\n\n__attribute__((objc_root_class))\n@interface Greeter\n+ (std::string)greet:(const std::string &)name;\n@end\n\n@implementation Greeter\n+ (std::string)greet:(const std::string &)name {\n    return \"Hello, \" + name + \"!\";\n}\n@end\n\nint main() {\n    std::string msg = [Greeter greet:\"Godbolt\"];\n    std::printf(\"%s\\n\", msg.c_str());\n    return 0;\n}",
		EditorLanguage: "objective-c",
		AsmLanguage:    "godbolt-asm",
		Image:          func(c ImageConfig) string { return "silkeh/clang:18" },
		FileName:       "main.mm",
		AsmCmd:         objcppAsmCmdWith("clang++"),
		ExecCmd:        objcppExecCmdWith("clang++"),
	},
}

func Compilers(images ImageConfig) map[string]Spec {
	out := make(map[string]Spec, len(compilerCatalog))
	for _, c := range compilerCatalog {
		out[c.ID] = Spec{
			Image:    c.Image(images),
			FileName: c.FileName,
			AsmCmd:   c.AsmCmd,
			ExecCmd:  c.ExecCmd,
		}
	}
	return out
}

func CompilerImages(images ImageConfig) []string {
	seen := make(map[string]struct{}, len(compilerCatalog))
	out := make([]string, 0, len(compilerCatalog))
	for _, c := range compilerCatalog {
		image := c.Image(images)
		if _, ok := seen[image]; ok {
			continue
		}
		seen[image] = struct{}{}
		out = append(out, image)
	}
	return out
}

func CompilerInfos() []CompilerInfo {
	infos := make([]CompilerInfo, 0, len(compilerCatalog))
	for _, c := range compilerCatalog {
		infos = append(infos, CompilerInfo{
			ID:             c.ID,
			Label:          c.Label,
			Modes:          c.Modes,
			Example:        c.Example,
			EditorLanguage: c.EditorLanguage,
			AsmLanguage:    c.AsmLanguage,
		})
	}
	return infos
}

func fl(opts []string) string {
	if len(opts) == 0 {
		return ""
	}
	return " " + strings.Join(opts, " ")
}

func cAsmCmdWith(compiler string) func(string, []string) string {
	return func(f string, o []string) string {
		return fmt.Sprintf("%s%s -g -S -fverbose-asm -o - %s 2>&1", compiler, fl(o), f)
	}
}

func cExecCmdWith(compiler string) func(string, []string) string {
	return func(f string, o []string) string {
		return fmt.Sprintf("%s%s %s -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", compiler, fl(o), f)
	}
}

func cppAsmCmdWith(compiler string) func(string, []string) string {
	return func(f string, o []string) string {
		return fmt.Sprintf("%s%s -g -S -fverbose-asm -o - %s 2>&1 | (c++filt -n 2>/dev/null || llvm-cxxfilt -n 2>/dev/null || cat)", compiler, fl(o), f)
	}
}

func cppExecCmdWith(compiler string) func(string, []string) string {
	return func(f string, o []string) string {
		return fmt.Sprintf("%s%s %s -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", compiler, fl(o), f)
	}
}

func javaAsmCmd(f string, o []string) string {
	return fmt.Sprintf("javac%s -g %s 2>&1 && javap -c -l -p Main", fl(o), f)
}

func javaExecCmd(f string, o []string) string {
	return fmt.Sprintf("javac%s %s >&2 || exit $?; exec java -cp . Main", fl(o), f)
}

func objcAsmCmdWith(compiler string) func(string, []string) string {
	return func(f string, o []string) string {
		return fmt.Sprintf("%s%s -g -S -fverbose-asm -o - %s 2>&1", compiler, fl(o), f)
	}
}

func objcExecCmdWith(compiler string) func(string, []string) string {
	return func(f string, o []string) string {
		return fmt.Sprintf("%s%s %s -lobjc -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", compiler, fl(o), f)
	}
}

func objcppAsmCmdWith(compiler string) func(string, []string) string {
	return func(f string, o []string) string {
		return fmt.Sprintf("%s%s -g -S -fverbose-asm -o - %s 2>&1 | (c++filt -n 2>/dev/null || llvm-cxxfilt -n 2>/dev/null || cat)", compiler, fl(o), f)
	}
}

func objcppExecCmdWith(compiler string) func(string, []string) string {
	return func(f string, o []string) string {
		return fmt.Sprintf("%s%s %s -lobjc -o /tmp/src/a.out >&2 || exit $?; exec /tmp/src/a.out", compiler, fl(o), f)
	}
}
