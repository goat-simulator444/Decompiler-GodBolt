#!/bin/sh
set -eu

API_URL="${API_URL:-http://localhost:8080}"
RUNS="${RUNS:-20}"
MODE="${MODE:-asm}"

request_duration() {
  language="$1"
  payload="$2"

  response="$(curl -sS -X POST "${API_URL}/compile" -H "Content-Type: application/json" --data "$payload")"
  duration="$(printf '%s' "$response" | sed -n 's/.*"durationMs"[[:space:]]*:[[:space:]]*\([0-9][0-9]*\).*/\1/p' | head -n 1)"

  if [ -z "$duration" ]; then
    printf '0'
    return
  fi

  printf '%s' "$duration"
}

run_benchmark() {
  language="$1"
  payload="$2"

  i=1
  total=0
  min=999999999
  max=0

  while [ "$i" -le "$RUNS" ]; do
    ms="$(request_duration "$language" "$payload")"
    total=$((total + ms))

    if [ "$ms" -lt "$min" ]; then
      min="$ms"
    fi
    if [ "$ms" -gt "$max" ]; then
      max="$ms"
    fi

    i=$((i + 1))
  done

  avg=$((total / RUNS))
  printf '%s mode=%s runs=%s min=%sms avg=%sms max=%sms\n' "$language" "$MODE" "$RUNS" "$min" "$avg" "$max"
}

kotlin_payload='{"language":"kotlin","mode":"'"${MODE}"'","options":[],"code":"fun main() { var s = 0; for (i in 0..50000) { s += i }; println(s) }"}'
java_payload='{"language":"android-java","mode":"'"${MODE}"'","options":[],"code":"class Main { public static void main(String[] args) { long s = 0; for (int i = 0; i <= 50000; i++) { s += i; } System.out.println(s); } }"}'

echo "Benchmarking API ${API_URL} (mode=${MODE}, runs=${RUNS})"
run_benchmark "kotlin" "$kotlin_payload"
run_benchmark "android-java" "$java_payload"