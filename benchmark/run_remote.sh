#!/usr/bin/env bash
# Runs on mintage-host-6 inside /tmp/laravel-bench. Emits results.ndjson.
set -u
cd "$(dirname "$0")"
DIR="$(pwd)"
RESULTS="$DIR/results.ndjson"
: > "$RESULTS"

HZ=$(getconf CLK_TCK)

cpu_ticks() { # utime+stime for pid
  awk '{print $14 + $15}' "/proc/$1/stat"
}

bench_app() {
  local name=$1 bin=$2
  echo "=== benching $name ===" >&2
  APP_ADDR=127.0.0.1:18000 "$bin" > "$DIR/$name.log" 2>&1 &
  local pid=$!
  local ready=0
  for _ in $(seq 1 100); do
    if curl -fsS -o /dev/null http://127.0.0.1:18000/; then ready=1; break; fi
    sleep 0.2
  done
  if [ "$ready" != 1 ]; then
    echo "{\"app\":\"$name\",\"event\":\"fatal\",\"msg\":\"server did not start\"}" >> "$RESULTS"
    kill "$pid" 2>/dev/null
    return 1
  fi

  # warmup so caches and thread pools settle
  ./loadgen -app "$name" -scenario warmup -url http://127.0.0.1:18000/ -c 10 -d 3 > /dev/null
  sleep 2
  local idle_kb peak_kb
  idle_kb=$(awk '/VmRSS:/{print $2}' "/proc/$pid/status")

  for scenario in light:10:10 medium:50:10 heavy:100:15; do
    local label=${scenario%%:*}
    local rest=${scenario#*:}
    local conc=${rest%%:*} dur=${rest##*:}
    for round in 1 2; do
      local t0 t1 cpu_pct line
      t0=$(cpu_ticks "$pid")
      line=$(./loadgen -app "$name" -scenario "$label" -round "$round" \
        -url http://127.0.0.1:18000/ -c "$conc" -d "$dur")
      t1=$(cpu_ticks "$pid")
      cpu_pct=$(awk -v a=$((t1 - t0)) -v hz="$HZ" -v d="$dur" \
        'BEGIN{printf "%.1f", a*100/hz/d}')
      echo "$line" | awk -v cpu="$cpu_pct" '{sub(/}$/, ",\"cpu_percent\":" cpu "}"); print}' >> "$RESULTS"
    done
  done

  peak_kb=$(awk '/VmHWM:/{print $2}' "/proc/$pid/status")
  local bin_mb threads
  bin_mb=$(du -m "$bin" | cut -f1)
  threads=$(ls "/proc/$pid/task" | wc -l)
  echo "{\"app\":\"$name\",\"event\":\"memory\",\"idle_rss_kb\":$idle_kb,\"peak_rss_kb\":$peak_kb,\"binary_mb\":$bin_mb,\"threads_after_load\":$threads}" >> "$RESULTS"

  kill "$pid" 2>/dev/null
  wait "$pid" 2>/dev/null
  sleep 2
}

bench_app go /tmp/laravel-bench/goapp
bench_app rust /tmp/laravel-bench/rustapp
echo "done" >&2
