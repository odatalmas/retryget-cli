# retryget-cli

Small GET retry runner for webhook smoke checks and payload endpoint probes. Reads one URL per line, retries transient failures with capped exponential backoff, and prints a tab-separated result row per target.

## Behavior

- Skips blank lines and lines starting with `#`.
- Accepts `http` and `https` URLs only.
- Defaults: 3 attempts, 10s request timeout, 250ms base delay, 4s max delay.
- Retries network errors, 408, 429, 500, 502, 503, 504.
- Stops immediately on other status codes.
- Delay doubles per attempt and never exceeds `--max-delay`.
- Exit code 1 when any URL fails; 2 for usage errors.

## Usage

```
go run . urls.txt --attempts 4
```

Sample `urls.txt`:

```
# webhook payload endpoints
http://127.0.0.1:8080/hooks/orders
http://127.0.0.1:8080/hooks/payments
```

Output columns: target, status, attempts, elapsed:

```
http://127.0.0.1:8080/hooks/orders	200	1	12ms
http://127.0.0.1:8080/hooks/payments	503	4	3.284s
```

## Flags

```
--attempts int       total tries per URL (default 3)
--timeout duration   per-request timeout (default 10s)
--base-delay duration first backoff step (default 250ms)
--max-delay duration backoff ceiling (default 4s)
```

## Caveats

- Sequential by design; one slow target blocks the rest.
- Response bodies are drained up to 1 MiB and discarded.
- No redirect policy override; Go's default client rules apply.
- Backoff has no jitter. Add it if many runners hit the same endpoint.

## Test

```
go test ./...
```
