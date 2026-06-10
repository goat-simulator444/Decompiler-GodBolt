# Fake Godbolt

Fake Godbolt is a self-hosted Compiler Explorer clone. Write code in the browser, inspect assembly or bytecode, and execute it inside sandboxed Docker containers.

## Features
- **Interactive UI**: Three-pane layout (source, assembly, output) using Monaco Editor.
- **Multiple Languages**: Supports Swift, Kotlin, Java, C, C++, Objective-C, and more.
- **Secure Sandboxing**: Executes user code in isolated Docker containers to prevent malicious actions.
- **Shareable Links**: Easily share code snippets, compilation flags, and language configurations.

## Project Architecture
- **[backend](backend/README.md)**: Go-based API gateway and compiler worker. Handles request validation, shortlink generation, caching, and containerized execution.
- **[frontend](frontend/README.md)**: Web interface built with HTML/CSS/JS and Monaco Editor. Served via Nginx.
- **[infra](infra/README.md)**: Infrastructure code including Docker Compose for local development and Terraform for AWS deployments.
- **[compiler-images](compiler-images/README.md)**: Dockerfiles and configurations for all supported compiler toolchains.

## Supported Compilers
The frontend loads its compiler list dynamically from the backend (`GET /compilers`).

| Family | Compiler IDs | Notes |
|---|---|---|
| Swift | `swift` | Swift 5.10, assembly and exec modes |
| Kotlin | `kotlin` | Kotlin 2.1.10, assembly via `javap`, exec via `kotlin` |
| Java | `android-java`, `android-java-23` | JDK 21 and 23 bytecode/execution |
| C | `c-gcc`, `c-clang`, `c-gcc-12`, `c-gcc-13`, `c-gcc-14`, `c-clang-16`, `c-clang-17`, `c-clang-18` | GCC and Clang variants |
| C++ | `cpp-g++`, `cpp-clang`, `cpp-gcc-12`, `cpp-gcc-13`, `cpp-gcc-14`, `cpp-g++-20`, `cpp-g++-23`, `cpp-clang-16`, `cpp-clang-17`, `cpp-clang-18` | GCC and Clang variants |
| Objective-C | `objc-clang-17`, `objc-clang-18` | Clang-based assembly and exec |
| Objective-C++ | `objcpp-clang-17`, `objcpp-clang-18` | Clang-based assembly and exec |

## Installation Manual and Step-by-Step Guide

### Prerequisites
Before you begin, ensure you have the following installed on your system:
- [Docker](https://docs.docker.com/get-docker/) (Version 20.10+ recommended)
- [Docker Compose](https://docs.docker.com/compose/install/) (V2 recommended)
- [Git](https://git-scm.com/downloads)

### Step 1: Clone the Repository
```bash
git clone https://github.com/your-username/fake-godbolt.git
cd fake-godbolt
```

### Step 2: Build the Compiler Images
The worker needs specific compiler images to run user code. You must build custom ones first:
```bash
# Build the Kotlin compiler image
cd compiler-images/kotlin
docker build -t comp-exe/kotlin:2.1.10 .
cd ../..
```
*(Note: The worker will attempt to pull standard images like `swift:5.10` or `gcc:13` automatically if they are missing, but custom images like `comp-exe/kotlin:2.1.10` must be built locally.)*

### Step 3: Start the Full Stack
Use Docker Compose to build and start the frontend, API gateway, compiler worker, and Redis server:
```bash
cd infra/compose
docker compose up --build
```
This command will:
1. Start a Redis instance for shortlink storage.
2. Build and start the `worker` service (which requires access to the Docker socket).
3. Wait for the `worker` to become healthy.
4. Build and start the `api` service.
5. Build and start the `frontend` Nginx service.

### Step 4: Access the Application
Once all services are running, open your web browser and navigate to:
```
http://localhost:3000
```
You should see the Fake Godbolt interface. You can select a language, write code, and click **Compile** or **Run**. The UI is served through nginx, which automatically proxies `/api` to the backend.

### Step 5: Stopping the Application
To stop the application, press `Ctrl+C` in your terminal if running in the foreground, or run the following in the `infra/compose` directory:
```bash
docker compose down
```

## Documentation
For more detailed information about individual components, please refer to the specific READMEs:
- [Backend Documentation](backend/README.md)
- [Frontend Documentation](frontend/README.md)
- [Infrastructure Documentation](infra/README.md)
- [Compiler Images Documentation](compiler-images/README.md)
