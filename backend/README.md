# Backend - Fake Godbolt

The backend is a high-performance Go-based system that powers the Fake Godbolt application. It consists of two main logical components running from a single codebase: an API Gateway and a Compiler Worker.

## Architecture

The backend is split into two distinct services:
1. **Compile API (`:8080`)**: The public-facing HTTP gateway. It handles incoming compilation and execution requests, performs validation, interfaces with Redis for generating and retrieving short links, and proxies validated jobs to the worker.
2. **Compiler Worker (`:8081`)**: The execution engine. It receives jobs from the API, spins up isolated Docker containers using the appropriate compiler toolchain, streams input, and captures output securely.

### Directory Structure
- `cmd/api/main.go`: Entry point for the Compile API service.
- `cmd/worker/main.go`: Entry point for the Compiler Worker service.
- `internal/core/`: Contains core logic for compilation, caching, shortlink management, and system types.
- `docs/`: Detailed architectural documentation.
- `scripts/`: Helper scripts for worker initialization and benchmarking.

## API Documentation
Detailed documentation about the API endpoints, caching mechanisms, and system architecture can be found in the `docs/` folder:
- [Architecture & Endpoints](docs/backend.md): Covers request/response formats, endpoints, and the sandbox execution model.
- [Caching Strategy](docs/cache.md): Details the API cache behavior, TTLs, and eviction policies.

## Local Development

### Prerequisites
- Go 1.21+
- Redis (for shortlinks)
- Docker (for the worker to execute compilations)

### Running Locally
To run the services locally without Docker Compose:

1. **Start Redis**:
   ```bash
   docker run --rm -p 6379:6379 redis:7-alpine
   ```

2. **Start the Worker**:
   The worker requires access to the Docker daemon.
   ```bash
   go run ./cmd/worker
   ```

3. **Start the API**:
   The API needs to know where the worker and Redis are located.
   ```bash
   WORKER_URL=http://localhost:8081/compile REDIS_ADDR=localhost:6379 go run ./cmd/api
   ```

## Docker Deployment
Standalone Dockerfiles are provided for both services:

```bash
# Build the images
docker build -f Dockerfile.api -t comp-exe-api .
docker build -f Dockerfile.worker -t comp-exe-worker .

# Run the worker (Requires Docker socket mount)
docker run -p 8081:8081 -v /var/run/docker.sock:/var/run/docker.sock comp-exe-worker

# Run the API
docker run -p 8080:8080 -e WORKER_URL=http://host.docker.internal:8081/compile comp-exe-api
```
*Note: For a fully integrated setup, use the Docker Compose configuration in the `../infra/` directory.*

## Performance Benchmarking
You can benchmark the performance of the compilation pipeline (useful for measuring JVM startup times vs native binaries):
```bash
chmod +x scripts/benchmark-java-kotlin.sh
API_URL=http://localhost:8080 RUNS=20 MODE=asm ./scripts/benchmark-java-kotlin.sh
```
The worker logs include per-request timing fields (`dockerRunMs`, `parseMs`) for deeper latency analysis.
