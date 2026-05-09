#!/usr/bin/env bash
# 把 Redis 里所有 key 按类型完整打印
set -euo pipefail

KCTL="${KCTL:-kubectl}"
POD="$($KCTL get pod -l app=redis -o jsonpath='{.items[0].metadata.name}')"

if [[ -z "$POD" ]]; then
  echo "no redis pod found" >&2
  exit 1
fi

run() { $KCTL exec "$POD" -- redis-cli "$@"; }

echo "==> redis pod: $POD"
echo "==> DBSIZE: $(run DBSIZE)"
echo

mapfile -t KEYS < <(run --scan)

if [[ ${#KEYS[@]} -eq 0 ]]; then
  echo "(empty)"
  exit 0
fi

for k in "${KEYS[@]}"; do
  type=$(run TYPE "$k" | tr -d '\r')
  ttl=$(run TTL  "$k" | tr -d '\r')
  printf '%-40s  type=%-6s ttl=%s\n' "$k" "$type" "$ttl"
  case "$type" in
    string) printf '   value: %s\n'    "$(run GET       "$k")" ;;
    set)    printf '   members: %s\n'  "$(run SMEMBERS  "$k" | paste -sd, -)" ;;
    hash)   run HGETALL "$k" | sed 's/^/   /' ;;
    list)   run LRANGE  "$k" 0 -1 | sed 's/^/   /' ;;
    zset)   run ZRANGE  "$k" 0 -1 WITHSCORES | sed 's/^/   /' ;;
    *)      echo "   (unsupported type)" ;;
  esac
done
