# Backend Cache

The API gateway (`cmd/api`) keeps an in-memory LRU cache to avoid sending identical compile/execute requests to the worker repeatedly.

## Cache Key

The key is SHA-256 over:
- `language`
- `code`
- `mode`
- `options`

So these are all different cache entries:
- same code with different flags
- same code with `mode: "asm"` vs `mode: "exec"`
- same code in different languages

## Cache Hit Flow

1. Client calls `POST /compile`.
2. API normalizes request and computes key.
3. API checks cache.
4. On hit:
   - returns cached JSON body directly
   - sets `X-Cache: HIT`
   - sets response field `cached: true`
   - does **not** call worker

## Cache Miss Flow

1. API forwards request to worker.
2. Worker returns compile result.
3. API stores response in cache **only when `success == true`**.
4. API returns result with `X-Cache: MISS`.

## What Gets Cached

The entire successful `CompileResponse` payload is cached, including:
- `success`
- `exitCode`
- `durationMs`
- `asm` (for asm mode)
- `stdout` / `stderr` (for exec mode)

## Eviction / Lifetime

- Policy: LRU (least recently used)
- Max entries: `CACHE_MAX_SIZE` (default `512`)
- TTL: `CACHE_TTL_MINUTES` (default `30`)

An entry is evicted when:
- cache exceeds max size (oldest recently-used item removed), or
- entry TTL has expired

## Configuration

| Env Var | Default | Description |
|---|---|---|
| `CACHE_MAX_SIZE` | `512` | Maximum number of entries |
| `CACHE_TTL_MINUTES` | `30` | Entry lifetime in minutes |

Related API vars:

| Env Var | Default | Description |
|---|---|---|
| `WORKER_URL` | `http://worker:8081/compile` | Worker endpoint |
| `REQUEST_TIMEOUT_MS` | `30000` | API timeout while waiting for worker |
