# Rinha de Backend 2026 — Fraud Detection (Go)

Exact-vector KNN fraud detection over 3,000,000 reference vectors, in Go, under
1 CPU / 350 MB. For each transaction we build the 14-dim vector, find the 5 nearest
references (Euclidean) and return `approved = frauds_among_5 < 3`.

## Result (local, this machine)

```
final_score 5577.8   (p99 1.63 ms → 2787 ; detection 4 FP / 0 FN / 0 err → 2790)
```

Detection is hardware-independent; p99 depends on the test host.

## Architecture

```
client → nginx (round-robin, :9999) → api1 / api2   (identical, stateless, read-only)
```

- **Exact methodology, proven.** Brute-force KNN with our vectorization reproduces the
  official k=5 labels on all 54,100 test entries (0 errors). References are 4-decimal,
  so storing `uint16 = round(v*10000)` is lossless; the query keeps full precision, so
  distance ordering matches the reference labeler exactly.
- **Fast search.** Partition by null-history, bucket by the 3 binary dims (a binary
  mismatch costs ≥1.0 in squared distance, so true neighbours always share them — verified
  zero crossings), then IVF (k-means cells) inside each bucket. ~99.99% decision accuracy
  at ~0.15 ms/query, tunable via `PROBES`.
- **Lean runtime.** fasthttp + a zero-alloc schema-specific JSON parser + 6 precomputed
  responses. The index is built at image-build time into `blob.bin` and `mmap`-ed at
  startup (instant start, ~10 MB RSS — the blob is reclaimable, shared page cache).

## Layout

```
cmd/server       fasthttp server + query path
cmd/preprocess   references.json.gz → blob.bin (k-means, blob layout)
cmd/validate     dev harness: accuracy vs brute-force oracle + latency sweep
internal/vectorize  payload → 14-dim vector (tests vs the two documented examples)
internal/fastjson   zero-alloc parser (tests vs encoding/json)
internal/index      bucket/IVF build, mmap blob, brute-force oracle
```

## Build & run locally (Docker only)

```bash
# 1. build the index blob (once; ~75s k-means)
docker run --rm -v "$PWD":/src -v <challenge-repo>:/repo:ro -w /src golang:1.26 \
  go run ./cmd/preprocess -refs /repo/resources/references.json.gz -out /src/blob.bin

# 2. run the stack
docker compose up -d --build

# 3. load test (from the challenge repo's test/ dir)
docker compose --profile test up --abort-on-container-exit
```

Tests: `docker run --rm -v "$PWD":/src -w /src golang:1.26 go test ./internal/...`

## Tuning knobs

- `PROBES` (env, default 48) — IVF cells probed per query; accuracy vs latency.
- `GOMAXPROCS` (env, default 1) — matched to the CPU quota.
- preprocess `-cell` / `-ivfmin` / `-iters` — cell size, IVF threshold, k-means iters.

## Submission notes

`docker-compose.yml` builds the image from the `Dockerfile` (no registry push needed);
the Rinha engine builds it. `blob.bin` is committed so the build is offline and
reproducible (its generator, `cmd/preprocess`, is included). Constraints met: 1 CPU
(0.425+0.425+0.15), 350 MB (158+158+32), bridge network, port 9999, LB does no logic.
