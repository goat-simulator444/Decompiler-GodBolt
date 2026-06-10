# Backend Service Docs

This backend has two services:
- `compile-api` on `:8080`
- `compiler-worker` on `:8081`

## Endpoints

### API (`:8080`)
- `GET /health`
- `GET /compilers`
- `POST /compile`
- `POST /shortlink`
- `GET /shortlink/{id}`

### Worker (`:8081`)
- `GET /health`
- `POST /compile` (internal use)

## Compiler Metadata (`GET /compilers`)

Frontend language and editor behavior should come from this endpoint.

Each item includes:
- `id`
- `label`
- `modes`
- `example`
- `editorLanguage`
- `asmLanguage`

## Request / Response (`POST /compile`)

Request:
```json
{
  "language": "swift",
  "code": "print(\"hello\")",
  "options": ["-O"],
  "mode": "asm"
}
```

Response:
```json
{
  "success": true,
  "exitCode": 0,
  "durationMs": 2340,
  "asm": "...",
  "asmLines": [
    { "text": "movl $1, %eax", "kind": "instruction", "source": { "line": 3 } }
  ],
  "timings": {
    "dockerRunMs": 2280,
    "parseMs": 12
  },
  "stdout": "",
  "stderr": "",
  "cached": false
}
```

`asmLines` carries parsed line metadata for frontend filtering and source/assembly mapping.

## Share Link Contract

`POST /shortlink` request body:

```json
{
  "v": 1,
  "language": "kotlin",
  "options": "-O",
  "code": "fun main(){ println(42) }",
  "asmFilters": {
    "directives": true,
    "comments": true,
    "labels": true,
    "metadata": true,
    "blank": true
  }
}
```

`POST /shortlink` response:

```json
{
  "id": "a1b2c3",
  "expiresInDays": 30
}
```

`GET /shortlink/{id}` returns JSON state payload only.

## Sandbox Model

Worker runs each compile in an isolated throwaway Docker container with strict restrictions:
- `--network none`
- `--read-only`
- `--tmpfs /tmp:rw,exec,nosuid,size=128m`
- `--tmpfs /root:rw,nosuid,size=32m`
- `--cap-drop ALL`
- `--security-opt no-new-privileges:true`
- `--pids-limit 64`
- `--memory 512m --memory-swap 512m`
- `--cpus 1`
- `--ulimit nofile=256:256`
- `--ulimit nproc=128:128`
- `--ulimit fsize=10485760:10485760`

## Startup Behavior

Worker startup verifies/pulls required compiler images before serving traffic.
Entrypoint script (`scripts/worker-start.sh`) also pre-pulls images in parallel.

## Related Docs

- Cache details: [cache.md](cache.md)
