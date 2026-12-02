#!/usr/bin/env bash
# Chirper API benchmark, modeled on Laravel's 2026 framework benchmark.
# Runs on the benchmark host next to chirper-go, chirper-rust, rampgen and
# schema.sql, and writes results_chirper.ndjson.
#
# Each app gets one CPU core. A throwaway MySQL container and the load
# generator are pinned to other cores. Nothing outside this directory and the
# temporary container is touched.
set -u
cd "$(dirname "$0")"
DIR="$(pwd)"
RESULTS="$DIR/results_chirper.ndjson"

APP_CPU="${APP_CPU:-2}"
DB_CPUS="${DB_CPUS:-3,4}"
GEN_CPUS="${GEN_CPUS:-5,6,7}"
MYSQL_IMAGE="${MYSQL_IMAGE:-mysql:8.4}"
DB_PORT="${DB_PORT:-13306}"
DB_NAME=laravel-bench-mysql
RAMP_END="${RAMP_END:-2000}"   # Laravel's script stops at 2,000 requests per second
RAMP_SECONDS="${RAMP_SECONDS:-1200}"
STEADY_SECONDS="${STEADY_SECONDS:-300}"
ORIGIN=http://127.0.0.1:18000
HZ=$(getconf CLK_TCK)

: > "$RESULTS"

MYSQL_ROOT_PASSWORD=$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9')
export MYSQL_ROOT_PASSWORD MYSQL_DATABASE=chirper
docker run -d --rm --name "$DB_NAME" --cpuset-cpus "$DB_CPUS" --memory 4g \
  -e MYSQL_ROOT_PASSWORD -e MYSQL_DATABASE -p "127.0.0.1:$DB_PORT:3306" \
  --tmpfs /var/lib/mysql "$MYSQL_IMAGE" > /dev/null || exit 1
trap 'docker stop "$DB_NAME" > /dev/null 2>&1' EXIT

db() { docker exec -i -e MYSQL_PWD="$MYSQL_ROOT_PASSWORD" "$DB_NAME" mysql -uroot -h127.0.0.1 chirper "$@"; }
for _ in $(seq 1 60); do
  db -e 'select 1' > /dev/null 2>&1 && break
  sleep 2
done
db < "$DIR/schema.sql" || { echo "could not load schema" >&2; exit 1; }
MYSQL_VERSION=$(db -N -e 'select version()')

export DATABASE_URL="mysql://root:$MYSQL_ROOT_PASSWORD@127.0.0.1:$DB_PORT/chirper"
export DB_CONNECTION=mysql DB_MAX_CONNECTIONS=20
export APP_ENV=production APP_DEBUG=false LOG_LEVEL=warning
export APP_ADDR=127.0.0.1:18000 APP_URL="$ORIGIN"

echo "{\"event\":\"setup\",\"app_cpus\":\"$APP_CPU\",\"db_cpus\":\"$DB_CPUS\",\"generator_cpus\":\"$GEN_CPUS\",\"mysql\":\"$MYSQL_VERSION\",\"db_pool\":$DB_MAX_CONNECTIONS,\"ramp_end_rps\":$RAMP_END,\"ramp_seconds\":$RAMP_SECONDS,\"steady_seconds\":$STEADY_SECONDS}" >> "$RESULTS"

generate() { taskset -c "$GEN_CPUS" ./rampgen -url "$ORIGIN" -hz "$HZ" "$@"; }

bench_app() {
  local name=$1 bin=$2
  echo "=== $name ===" >&2
  taskset -c "$APP_CPU" "$bin" > "$DIR/chirper-$name.log" 2>&1 &
  local pid=$!
  local ready=0
  for _ in $(seq 1 100); do
    if curl -fsS -o /dev/null "$ORIGIN/up"; then ready=1; break; fi
    sleep 0.2
  done
  if [ "$ready" != 1 ]; then
    echo "{\"app\":\"$name\",\"event\":\"fatal\",\"msg\":\"server did not start\"}" >> "$RESULTS"
    kill "$pid" 2> /dev/null
    return 1
  fi

  # Warm the database, connection pool and prepared statements; not recorded.
  generate -app "$name" -profile steady -start 200 -end 200 -d 20 -pid "$pid" > /dev/null
  sleep 3

  generate -app "$name" -profile steady -d "$STEADY_SECONDS" -pid "$pid" >> "$RESULTS"
  sleep 3
  generate -app "$name" -profile ramp -end "$RAMP_END" -d "$RAMP_SECONDS" -pid "$pid" >> "$RESULTS"

  local peak_kb bin_mb threads
  peak_kb=$(awk '/VmHWM:/{print $2}' "/proc/$pid/status")
  bin_mb=$(du -m "$bin" | cut -f1)
  threads=$(ls "/proc/$pid/task" | wc -l)
  echo "{\"app\":\"$name\",\"event\":\"process\",\"peak_rss_kb\":$peak_kb,\"binary_mb\":$bin_mb,\"threads\":$threads}" >> "$RESULTS"

  kill "$pid" 2> /dev/null
  wait "$pid" 2> /dev/null
  sleep 3
}

bench_app go "$DIR/chirper-go"
bench_app rust "$DIR/chirper-rust"
echo "done" >&2
