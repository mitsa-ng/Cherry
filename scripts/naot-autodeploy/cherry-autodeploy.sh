#!/bin/bash
# Naot Play auto-deploy: install the newest naot-server build from the GitHub release naot-deploy, and roll back to the
# previous binary and data when it does not come up healthy. Run by cherry-autodeploy.timer; safe to run by hand.
set -euo pipefail

BASE=${CHERRY_DEPLOY_BASE:-https://github.com/mitsa-ng/Cherry/releases/download/naot-deploy}
BIN=/opt/cherry/cherry
DATA=/var/lib/cherry
STATE=/var/lib/cherry-deploy
HEALTH=http://127.0.0.1:8099/debug/vars
KEEP_SNAPSHOTS=5

mkdir -p "$STATE/snapshots"
exec 9>"$STATE/lock"
flock -n 9 || { echo "another deploy is running"; exit 0; }

log() { echo "$*"; echo "$(date -Is) $*" >> "$STATE/history.log"; }

healthy() { [ "$(curl -s -o /dev/null -m 5 -w '%{http_code}' "$HEALTH")" = 200 ]; }

# Up within 90 s, then still up 30 s later on the same process (no crash and restart in between).
check() {
  local pid
  for _ in $(seq 1 30); do sleep 3; healthy && break; done
  healthy || { log "health: no answer within 90 s"; return 1; }
  pid=$(systemctl show -p MainPID --value cherry)
  sleep 30
  systemctl is-active -q cherry || { log "health: cherry stopped"; return 1; }
  [ "$(systemctl show -p MainPID --value cherry)" = "$pid" ] || { log "health: cherry restarted"; return 1; }
  healthy || { log "health: no answer after 30 s"; return 1; }
}

rel=$(curl -fsSL -m 30 "$BASE/release.txt") || { echo "no release.txt"; exit 0; }
read -r commit sum <<<"$rel"
[[ "$commit" =~ ^[0-9a-f]{40}$ && "$sum" =~ ^[0-9a-f]{64}$ ]] || { log "bad release.txt: $rel"; exit 0; }
[ "$commit" = "$(cat "$STATE/current" 2>/dev/null)" ] && exit 0
grep -qx "$commit" "$STATE/bad" 2>/dev/null && exit 0

curl -fsSL -m 300 -o "$STATE/incoming" "$BASE/cherry-linux-amd64" || { log "download failed for $commit"; exit 0; }
# A mismatch is a release still being replaced: try again next time.
echo "$sum  $STATE/incoming" | sha256sum -c --quiet - || { log "sha256 mismatch for $commit, retry later"; rm -f "$STATE/incoming"; exit 0; }
chmod 755 "$STATE/incoming"

ts=$(date +%Y%m%d-%H%M%S)
snap="$STATE/snapshots/$ts.tar.gz"
log "deploying $commit"
systemctl stop cherry
tar -C "$(dirname "$DATA")" -czpf "$snap" "$(basename "$DATA")"
cp -p "$BIN" "$BIN.prev"
install -m 755 "$STATE/incoming" "$BIN"
rm -f "$STATE/incoming"
systemctl reset-failed cherry 2>/dev/null || true
systemctl start cherry || true

if check; then
  echo "$commit" > "$STATE/current"
  log "deployed $commit"
else
  log "rolling back $commit"
  systemctl stop cherry || true
  mv "$DATA" "$DATA.failed-$ts"
  tar -C "$(dirname "$DATA")" -xzpf "$snap"
  install -m 755 "$BIN.prev" "$BIN"
  echo "$commit" >> "$STATE/bad"
  systemctl reset-failed cherry 2>/dev/null || true
  systemctl start cherry || true
  if check; then log "rolled back to the previous binary; $commit marked bad (data of the failed run: $DATA.failed-$ts)"
  else log "ROLLBACK UNHEALTHY: check cherry by hand"; exit 1; fi
fi

ls -1t "$STATE/snapshots"/*.tar.gz | tail -n +$((KEEP_SNAPSHOTS + 1)) | xargs -r rm -f
