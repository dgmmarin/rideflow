#!/usr/bin/env bash
# smoke-test.sh — end-to-end happy-path rider journey against a running stack.
#
# Usage:
#   docker compose -f docker/docker-compose.yml up -d
#   ./scripts/smoke-test.sh
#
# The script walks through the full rider workflow:
#   1. Rider registers / logs in (OTP auth)
#   2. Driver registers / logs in
#   3. Driver goes online
#   4. Rider requests a price quote
#   5. Rider creates a trip
#   6. Driver accepts the trip (matching)
#   7. Driver completes the trip
#   8. Rider submits a rating
#
# Exit codes: 0 = all checks passed, 1 = failure.
# Requires: curl, jq.

set -euo pipefail

GW="${GATEWAY_URL:-http://localhost:8080}"
SIGNING_KEY="${JWT_SIGNING_KEY:-dev-only-not-secret}"

RED='\033[0;31m'
GRN='\033[0;32m'
YEL='\033[1;33m'
NC='\033[0m'

pass() { echo -e "${GRN}[PASS]${NC} $*"; }
fail() { echo -e "${RED}[FAIL]${NC} $*" >&2; exit 1; }
step() { echo -e "\n${YEL}==>${NC} $*"; }

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}
require_cmd curl
require_cmd jq

# ── helpers ──────────────────────────────────────────────────────────────────

# post <path> [token] <json_body> → response body
post() {
  local path="$1" token="${2:-}" body="${3:-}"
  local auth_header=()
  if [[ -n "$token" ]]; then
    auth_header=(-H "Authorization: Bearer $token")
  fi
  curl -sf -X POST "$GW$path" \
    -H "Content-Type: application/json" \
    "${auth_header[@]}" \
    -d "$body"
}

# get <path> <token> → response body
get() {
  local path="$1" token="$2"
  curl -sf "$GW$path" -H "Authorization: Bearer $token"
}

# wait_healthz — poll /healthz until it responds 200 (max 60 s)
wait_healthz() {
  step "Waiting for gateway to be healthy"
  local i
  for i in $(seq 1 60); do
    if curl -sf "$GW/healthz" >/dev/null 2>&1; then
      pass "Gateway healthy"
      return
    fi
    sleep 1
  done
  fail "Gateway did not become healthy within 60 s"
}

# ── OTP helpers ───────────────────────────────────────────────────────────────
# In the local dev stack the auth service accepts any 6-digit code.
# We hard-code "123456" which the stub always accepts.
DEV_OTP_CODE="123456"

login() {
  local phone="$1"
  local challenge
  challenge=$(post "/v1/auth/otp" "" "{\"phone\":\"$phone\"}" | jq -r '.challenge_id')
  [[ -n "$challenge" && "$challenge" != "null" ]] || fail "OTP request failed for $phone"

  local tokens
  tokens=$(post "/v1/auth/verify" "" \
    "{\"challenge_id\":\"$challenge\",\"code\":\"$DEV_OTP_CODE\"}")
  echo "$tokens" | jq -r '.access_token'
}

# ── main flow ─────────────────────────────────────────────────────────────────

wait_healthz

# 1. Rider auth
step "Rider login"
RIDER_PHONE="+15550001111"
RIDER_TOKEN=$(login "$RIDER_PHONE")
[[ -n "$RIDER_TOKEN" && "$RIDER_TOKEN" != "null" ]] || fail "Rider login failed"
pass "Rider access token obtained"

# 2. Driver auth
step "Driver login"
DRIVER_PHONE="+15550002222"
DRIVER_TOKEN=$(login "$DRIVER_PHONE")
[[ -n "$DRIVER_TOKEN" && "$DRIVER_TOKEN" != "null" ]] || fail "Driver login failed"
pass "Driver access token obtained"

# 3. Driver registers vehicle and goes online
step "Driver goes online"
post "/v1/drivers/me/online" "$DRIVER_TOKEN" \
  '{"lat":37.7749,"lng":-122.4194}' >/dev/null \
  || fail "Driver online failed"
pass "Driver online"

# 4. Rider requests a price quote
step "Rider requests quote"
QUOTE=$(post "/v1/quotes" "$RIDER_TOKEN" \
  '{"pickup":{"lat":37.7749,"lng":-122.4194},
    "dropoff":{"lat":37.8044,"lng":-122.2712},
    "product_type":"economy"}')
QUOTE_ID=$(echo "$QUOTE" | jq -r '.quote_id // .id // empty')
[[ -n "$QUOTE_ID" ]] || fail "Quote response missing quote_id: $QUOTE"
pass "Quote obtained: $QUOTE_ID"

# 5. Rider creates a trip
step "Rider creates trip"
TRIP=$(post "/v1/trips" "$RIDER_TOKEN" \
  "{\"quote_id\":\"$QUOTE_ID\",
    \"pickup\":{\"lat\":37.7749,\"lng\":-122.4194,\"address\":\"Market St\"},
    \"dropoff\":{\"lat\":37.8044,\"lng\":-122.2712,\"address\":\"Broadway\"}}")
TRIP_ID=$(echo "$TRIP" | jq -r '.id // empty')
[[ -n "$TRIP_ID" ]] || fail "Trip response missing id: $TRIP"
TRIP_STATUS=$(echo "$TRIP" | jq -r '.status // empty')
pass "Trip created: $TRIP_ID (status=$TRIP_STATUS)"

# 6. Driver accepts the trip
step "Driver accepts trip"
post "/v1/trips/$TRIP_ID/accept" "$DRIVER_TOKEN" '{}' >/dev/null \
  || fail "Driver accept failed"
pass "Driver accepted trip $TRIP_ID"

# Verify trip moved to MATCHED
TRIP_AFTER=$(get "/v1/trips/$TRIP_ID" "$RIDER_TOKEN")
MATCHED_STATUS=$(echo "$TRIP_AFTER" | jq -r '.status // empty')
[[ "$MATCHED_STATUS" == "matched" || "$MATCHED_STATUS" == "MATCHED" ]] \
  || fail "Trip status after accept: expected matched, got $MATCHED_STATUS"
pass "Trip status is $MATCHED_STATUS"

# 7. Driver completes the trip
step "Driver completes trip"
post "/v1/trips/$TRIP_ID/complete" "$DRIVER_TOKEN" '{}' >/dev/null \
  || fail "Trip complete failed"
pass "Trip completed"

TRIP_FINAL=$(get "/v1/trips/$TRIP_ID" "$RIDER_TOKEN")
FINAL_STATUS=$(echo "$TRIP_FINAL" | jq -r '.status // empty')
[[ "$FINAL_STATUS" == "completed" || "$FINAL_STATUS" == "COMPLETED" ]] \
  || fail "Trip status after complete: expected completed, got $FINAL_STATUS"
pass "Trip status is $FINAL_STATUS"

# 8. Rider submits a rating
step "Rider rates driver"
post "/v1/trips/$TRIP_ID/ratings" "$RIDER_TOKEN" \
  '{"score":5,"comment":"Great ride!"}' >/dev/null \
  || fail "Rating submission failed"
pass "Rating submitted"

echo -e "\n${GRN}=== All smoke tests passed ===${NC}"
