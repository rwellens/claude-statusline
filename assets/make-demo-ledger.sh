#!/usr/bin/env bash
# Writes a fake cost ledger for the `costs` demo. Usage: make-demo-ledger.sh <costs-dir>
set -euo pipefail

dir="$1/sessions"
mkdir -p "$dir"
today=$(date +%F)
yesterday=$(date -v-1d +%F)  # macOS date
two_days_ago=$(date -v-2d +%F)

# record <session> <machine> <cwd> <total> <last> <days-json>
record() {
  printf '{"session":"%s","machine":"%s","cwd":"%s","total_usd":%s,"last_usd":%s,"days":%s,"updated":"%sT12:00:00+01:00"}\n' \
    "$1" "$2" "$3" "$4" "$5" "$6" "$today" > "$dir/$1.json"
}

record s1 laptop "~/projects/api" 4.90 4.90 "{\"$two_days_ago\":1.40,\"$yesterday\":3.50}"
record s2 server "~/projects/worker" 6.80 6.80 "{\"$yesterday\":4.10,\"$today\":2.70}"
record s3 laptop "~/projects/docs" 1.20 1.20 "{\"$today\":1.20}"
