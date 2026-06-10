package core

import "testing"

func TestCompilersIncludeVersionedGCCAndClangEntries(t *testing.T) {
	specs := Compilers(testImageConfig())

	expectedImages := map[string]string{
		"c-gcc-12":     "gcc:12",
		"c-gcc-13":     "gcc:13",
		"c-gcc-14":     "gcc:14",
		"c-clang-16":   "silkeh/clang:16",
		"c-clang-17":   "silkeh/clang:17",
		"c-clang-18":   "silkeh/clang:18",
		"cpp-gcc-12":   "gcc:12",
		"cpp-gcc-13":   "gcc:13",
		"cpp-gcc-14":   "gcc:14",
		"cpp-clang-16": "silkeh/clang:16",
		"cpp-clang-17": "silkeh/clang:17",
		"cpp-clang-18": "silkeh/clang:18",
		"android-java":    "eclipse-temurin:21-jdk",
		"android-java-23": "eclipse-temurin:23-jdk",
		"objc-clang-17": "silkeh/clang:17",
		"objc-clang-18": "silkeh/clang:18",
		"objcpp-clang-17": "silkeh/clang:17",
		"objcpp-clang-18": "silkeh/clang:18",
	}

	for id, wantImage := range expectedImages {
		spec, ok := specs[id]
		if !ok {
			t.Fatalf("expected compiler %q to be registered", id)
		}
		if spec.Image != wantImage {
			t.Fatalf("compiler %q image = %q, want %q", id, spec.Image, wantImage)
		}
	}

	removedIDs := []string{"golang", "python-3.10", "python-3.12", "r"}
	for _, id := range removedIDs {
		if _, ok := specs[id]; ok {
			t.Fatalf("expected compiler %q to be removed", id)
		}
	}
}

func TestCompilerImagesAreUniqueAndIncludeVersionedToolchains(t *testing.T) {
	images := CompilerImages(testImageConfig())
	seen := make(map[string]int, len(images))
	for _, image := range images {
		seen[image]++
	}

	for image, count := range seen {
		if count != 1 {
			t.Fatalf("image %q appeared %d times", image, count)
		}
	}

	expectedImages := []string{
		"swift:5.10",
		"danysk/kotlin:1.9.21",
		"eclipse-temurin:21-jdk",
		"eclipse-temurin:23-jdk",
		"gcc:12",
		"gcc:13",
		"gcc:14",
		"silkeh/clang:16",
		"silkeh/clang:17",
		"silkeh/clang:18",
	}

	for _, image := range expectedImages {
		if seen[image] != 1 {
			t.Fatalf("expected image %q to be present exactly once, got %d", image, seen[image])
		}
	}
}

func testImageConfig() ImageConfig {
	return ImageConfig{
		Swift:    "swift:5.10",
		Kotlin:   "danysk/kotlin:1.9.21",
		Java:     "eclipse-temurin:21-jdk",
		CGCC:     "gcc:13",
		CClang:   "silkeh/clang:18",
		CppGCC:   "gcc:13",
		CppClang: "silkeh/clang:18",
	}
}
