#!/usr/bin/env bash
# dev-otp.sh — print the most recent OTP code the auth service "sent".
# The local SMS provider only logs the code, so this greps the auth logs.
#   scripts/dev-otp.sh          # latest code
#   scripts/dev-otp.sh -f       # follow (live) — prints each new code as it's issued
set -euo pipefail
cd "$(dirname "$0")/.."
CF=(-f docker/docker-compose.yml -f docker/docker-compose.local.yml)

if [[ "${1:-}" == "-f" ]]; then
  docker compose "${CF[@]}" logs -f auth 2>/dev/null \
    | grep --line-buffered '"OTP dispatched (stub)"' \
    | grep --line-buffered -oE '"phone":"[^"]+"|"code":"[0-9]+"'
else
  line=$(docker compose "${CF[@]}" logs auth 2>/dev/null | grep '"OTP dispatched (stub)"' | tail -1)
  [[ -z "$line" ]] && { echo "no OTP issued yet — tap 'Send code' in the app first"; exit 1; }
  phone=$(grep -oE '"phone":"[^"]+"' <<<"$line" | cut -d'"' -f4)
  code=$(grep -oE '"code":"[0-9]+"' <<<"$line" | grep -oE '[0-9]+')
  echo "phone=$phone  code=$code"
fi
