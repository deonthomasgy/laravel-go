# Benchmarks — Laravel Go vs Laravel for Rust

Two reproducible benchmarks comparing Laravel Go with Laravel for Rust
([laravel/rust-framework](https://github.com/laravel/rust-framework)). Results are
published on the documentation site at <https://laravel-go-docs.netlify.app/benchmark/>.

- **Database API on one core** (`chirper/`): a small JSON API on MySQL with the
  server pinned to one CPU core and the request rate ramped until it falls behind. Modeled
  on [Laravel's 2026 framework benchmark](https://laravel.com/blog/laravel-rust-benchmark).
- **Plain-text route on all cores**: a hello-world route under closed-loop load.

## Layout

- `goapp/` — minimal Laravel Go application (plain-text `/`, `net/http`).
- `rustapp/` — minimal Laravel for Rust application (plain-text `/`, default features, axum/tokio), path-dependent on a local `laravel-rust-framework` checkout.
- `loadgen/` — closed-loop keep-alive HTTP load generator; emits one JSON report line per run.
- `run_remote.sh` — benchmark runner meant to execute on the benchmark host (builds nothing; expects binaries next to it).
- `chirper/goapp/` — Chirper API on Laravel Go. Laravel Go has no database layer
  yet, so it uses `database/sql` with the same three queries per page that
  Laravel for Rust's paginator and eager loader run.
- `chirper/rustapp/` — Chirper API on Laravel for Rust (models, eager loading, paginator).
- `chirper/rampgen/` — open-loop load generator following the request mix and
  timing of Laravel's k6 script; emits one JSON line per 10-second window.
- `chirper/schema.sql` — 10 authors and 200 chirps.
- `chirper/run_chirper.sh` — runner for the benchmark host: starts a throwaway
  MySQL container, pins each app to one core, runs a steady and a ramp profile.
- `gen_page.py` + `page.template.html` — render `results.ndjson` into a self-contained
  HTML report; also publish it to `docs/public/benchmark/index.html`.
- `results.ndjson` / `results_chirper.ndjson` / `host_env.json` — latest results and host facts embedded in the page.

## Running

Build the three binaries (Go 1.27+, Rust stable, x86_64-linux) and run everything
on the benchmark host:

```bash
(cd goapp   && CGO_ENABLED=0 go build -o ../out/goapp .)
(cd loadgen && CGO_ENABLED=0 go build -o ../out/loadgen .)
(cd rustapp && cargo build --release && cp target/release/rustapp ../out/rustapp)

# point rustapp's laravel-rust path dependency at your framework checkout first
ssh <host> 'mkdir -p /tmp/laravel-bench'
scp out/goapp out/rustapp out/loadgen run_remote.sh <host>:/tmp/laravel-bench/
ssh <host> 'cd /tmp/laravel-bench && chmod +x goapp rustapp loadgen run_remote.sh && ./run_remote.sh'

scp <host>:/tmp/laravel-bench/results.ndjson results.ndjson
python3 gen_page.py   # writes index.html and docs/public/benchmark/index.html
```

## Method

Both apps serve one plain-text route on `127.0.0.1:18000`. On the benchmark host,
each server is warmed up (10 connections, 3 s), idle RSS (`VmRSS`) is read, then
three closed-loop scenarios run for two rounds each: 10 connections × 10 s,
50 × 10 s, 100 × 15 s. Peak RSS is `VmHWM`; CPU is utime+stime over each window.
Latency is per-request round-trip time in the load generator.

## Database API on one core

Build the two apps and the generator, then run everything on the benchmark host.
The host needs Docker and a `mysql:8.4` image; the runner starts its own MySQL
container on `127.0.0.1:13306` and removes it when it finishes.

```bash
(cd chirper/goapp   && CGO_ENABLED=0 go build -o ../../out/chirper-go .)
(cd chirper/rampgen && CGO_ENABLED=0 go build -o ../../out/rampgen .)
(cd chirper/rustapp && cargo build --release && cp target/release/chirper-rust ../../out/chirper-rust)

scp out/chirper-go out/chirper-rust out/rampgen chirper/schema.sql chirper/run_chirper.sh <host>:/tmp/laravel-bench/
ssh <host> 'cd /tmp/laravel-bench && DB_CPUS=3,4,5 GEN_CPUS=6,7 RAMP_END=10000 ./run_chirper.sh'

scp <host>:/tmp/laravel-bench/results_chirper.ndjson results_chirper.ndjson
python3 gen_page.py
```

Each app is pinned to one core (`APP_CPU`, default 2). After a 20-second warm-up
the runner holds 50 requests per second for 5 minutes, then ramps from 1 to
`RAMP_END` requests per second over 20 minutes (Laravel's script stops at 2,000;
both apps pass that on current hardware, so the published run uses 10,000).
Requests are 50% newest page, 20% next page, 10% previous page and 20% single
chirps, with a 5-second timeout and at most 1,500 in flight. Peak throughput is
the best 10-second window in which every scheduled request was served.
