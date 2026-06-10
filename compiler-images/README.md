# Compiler Images - Fake Godbolt

This directory contains the Dockerfiles and configurations used to build the compiler toolchain environments.

When a user submits code, the `compiler-worker` spins up a secure, isolated Docker container based on one of the images defined here. These images act as the build inputs for the compiler catalog exposed by the backend.

## Supported Compilers & Baselines

| Directory | Base Image | Resulting Tag | Notes |
|---|---|---|---|
| `swift/` | `swift:5.10` | `swift:5.10` | Used for Swift assembly and execution. |
| `kotlin/` | `eclipse-temurin:21-jdk` | `comp-exe/kotlin:2.1.10` | Installs Kotlin 2.1.10 on top of JDK 21. |
| `android-java/` | `eclipse-temurin:21-jdk` | `eclipse-temurin:21-jdk` | Java 21 baseline. |
| `android-java-17/`| `eclipse-temurin:17-jdk` | `eclipse-temurin:17-jdk` | Java 17 baseline. |
| `android-java-23/`| `eclipse-temurin:23-jdk` | `eclipse-temurin:23-jdk` | Java 23 baseline. |
| `c/` | `gcc:13` | `gcc:13` | GCC toolchain for C builds. |
| `cpp/` | `gcc:13` | `gcc:13` | GCC toolchain for C++ builds. |

*(Note: `objc/` and `kotlin-native/` are placeholders for future integrations.)*

## Building Custom Images

Some images are standard upstream images (like `gcc:13`), while others include custom layers (like `kotlin/`). Custom images must be built manually or via a CI/CD pipeline before the worker can use them.

### Building the Kotlin Image
```bash
cd kotlin
docker build -t comp-exe/kotlin:2.1.10 .
```

## Smoke Tests

To ensure that the images are functioning correctly, each compiler directory includes a minimal source file or inline script for smoke testing.

### Example Smoke Tests
**Swift:**
```bash
docker run --rm swift:5.10 sh -c "echo 'print(\"ok\")' > /tmp/t.swift && swiftc -S -o - /tmp/t.swift"
```

**Kotlin:**
```bash
docker run --rm comp-exe/kotlin:2.1.10 sh -c "echo 'fun main(){println(\"ok\")}' > /tmp/T.kt && kotlinc /tmp/T.kt -d /tmp/o.jar && javap -c -p -cp /tmp/o.jar TKt"
```

**Java 21:**
```bash
docker run --rm eclipse-temurin:21-jdk sh -c "echo 'class T{public static void main(String[] a){System.out.println(\"ok\");}}' > /tmp/T.java && javac /tmp/T.java -d /tmp && javap -c -p -cp /tmp T"
```

## Adding a New Compiler Language

To add support for a new language:
1. Create a new directory (e.g., `rust/`) and a `Dockerfile` that installs the required toolchain.
2. Add a basic `smoke-test` file in the directory to verify the compiler flags.
3. Update the backend mapping in `backend/internal/core/compiler.go`.
4. Update the frontend UI selector if it should be user-facing.

## Security & Hardening Guidelines
- **Pin Base Images**: Always use digest SHAs for base images to prevent supply chain attacks.
- **Least Privilege**: Configure the Dockerfile to execute the compiler as a non-root user.
- **Minimize Attack Surface**: Strip out unnecessary system utilities from the image.
- **SBOM**: Add Software Bill of Materials generation to CI.
