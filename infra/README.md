# Infrastructure - Fake Godbolt

This directory contains the orchestration, deployment, and infrastructure configuration files required to run Fake Godbolt reliably.

## Directory Structure
- `compose/`: Docker Compose configurations for local development and self-hosted deployments.
- `terraform/`: Infrastructure-as-Code (IaC) templates for deploying scalable cloud resources.

## Local & Self-Hosted Deployment (Docker Compose)

The easiest way to run the entire Fake Godbolt stack is using Docker Compose. The configuration in `compose/docker-compose.yml` links the frontend, API, worker, and Redis caching layer into a cohesive environment.

### Prerequisites
- Docker & Docker Compose installed.
- Ensure all repository subdirectories (`backend`, `frontend`, `compiler-images`) are present and intact next to each other.

### Running the Stack
Navigate to the `compose` directory and start the services:

```bash
cd compose
docker compose up --build
```

### Services Overview
| Service Name | Internal Port | External Port | Description |
|---|---|---|---|
| **frontend** | `80` | `3000` | Nginx server hosting the browser UI. Accessible at `http://localhost:3000`. |
| **api** | `8080` | `8080` | Public Go API gateway. Handles validation and shortlinks. |
| **worker** | `8081` | *(Internal only)* | Execution engine. Mounts the Docker socket to spin up compiler containers. |
| **redis** | `6379` | *(Internal only)* | In-memory datastore for caching and shortlink state storage. |

### Startup Sequence & Health Checks
The stack employs a strict dependency chain:
1. `worker` starts and pulls necessary compiler images (acting as a health gate).
2. `api` waits until the `worker` health check passes (all images pulled and HTTP responding).
3. `frontend` starts and proxies `/api` requests to the API gateway.

### Environment Variables
All configuration is handled via environment variables inside the Compose file. Check the `backend/README.md` for a complete list of valid environment properties.

