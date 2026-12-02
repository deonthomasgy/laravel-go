# Benchmarks — Laravel Go vs Laravel for Rust

Reproducible microbenchmark comparing Laravel Go with Laravel for Rust
([laravel/rust-framework](https://github.com/laravel/rust-framework)) on memory,
speed, and request throughput. Results are published on the documentation site
at <https://laravel-go-docs.netlify.app/benchmark/>.

## Layout

- `goapp/` — minimal Laravel Go application (plain-text `/`, `net/http`).
- `rustapp/` — minimal Laravel for Rust application (plain-text `/`, default features, axum/tokio), path-dependent on a local `laravel-rust-framework` checkout.
- `loadgen/` — closed-loop keep-alive HTTP load generator; emits one JSON report line per run.
- `run_remote.sh` — benchmark runner meant to execute on the benchmark host (builds nothing; expects binaries next to it).
- `gen_page.py` + `page.template.html` — render `results.ndjson` into a self-contained
  HTML report; also publish it to `docs/public/benchmark/index.html`.
- `results.ndjson` / `host_env.json` — latest results and host facts embedded in the page.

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
