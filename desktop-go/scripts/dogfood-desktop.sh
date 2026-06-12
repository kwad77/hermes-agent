#!/usr/bin/env bash
set -euo pipefail

# Reusable point-click dogfood harness for the Gio Hermes Desktop prototype.
# It launches the real binary in a controlled Xvfb :77 session, clicks through
# Pincher navigation plus chat input/send, and saves screenshots/logs outside
# the repository by default so dogfood runs do not dirty the working tree.

REPO_ROOT=${REPO_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}
DESKTOP=${DESKTOP:-$REPO_ROOT/desktop-go}
DOGFOOD_OUTPUT_ROOT=${HERMES_DOGFOOD_OUTPUT_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/hermes/dogfood}
OUT=${OUT:-$DOGFOOD_OUTPUT_ROOT/hermes-desktop-go-$(date +%Y%m%d-%H%M%S)}
DISPLAY_ID=${DISPLAY_ID:-:77}
XROOT=${XROOT:-$HOME/tools/xvfb-root}
GUIROOT=${GUIROOT:-$HOME/tools/gui-dev-root}
BIN=${BIN:-$DESKTOP/bin/hermes-desktop}

mkdir -p "$OUT/logs" "$OUT/screenshots" "$OUT/runtime"
chmod 700 "$OUT/runtime"
: >"$OUT/checks.jsonl"

log() { printf '[dogfood] %s\n' "$*" | tee -a "$OUT/logs/harness.log"; }
run_logged() { log "$*"; "$@" 2>&1 | tee -a "$OUT/logs/harness.log"; }
need() { command -v "$1" >/dev/null 2>&1 || { log "missing command: $1"; exit 127; }; }
record_check() {
  local name=$1 status=$2 screenshot=${3:-} note=${4:-}
  python3 - "$OUT/checks.jsonl" "$name" "$status" "$screenshot" "$note" <<'PY'
import json, sys
path, name, status, screenshot, note = sys.argv[1:]
row = {"name": name, "status": status}
if screenshot:
    row["screenshot"] = screenshot
if note:
    row["note"] = note
with open(path, "a", encoding="utf-8") as fh:
    fh.write(json.dumps(row, separators=(",", ":")) + "\n")
PY
}

need timeout
need hermes

XVFB_BIN=${XVFB_BIN:-$XROOT/usr/bin/Xvfb}
XDOTOOL_BIN=${XDOTOOL_BIN:-$XROOT/usr/bin/xdotool}
SCROT_BIN=${SCROT_BIN:-$XROOT/usr/bin/scrot}
WMCTRL_BIN=${WMCTRL_BIN:-$XROOT/usr/bin/wmctrl}

for path in "$XVFB_BIN" "$XDOTOOL_BIN" "$SCROT_BIN" "$WMCTRL_BIN"; do
  if [[ ! -x "$path" ]]; then
    log "missing GUI helper: $path"
    exit 127
  fi
done

export LD_LIBRARY_PATH="$GUIROOT/usr/lib/aarch64-linux-gnu:$XROOT/usr/lib/aarch64-linux-gnu:${LD_LIBRARY_PATH:-}"
export IMLIB2_LOADER_PATH="$XROOT/usr/lib/aarch64-linux-gnu/imlib2/loaders"
export DISPLAY="$DISPLAY_ID"
export XDG_SESSION_TYPE=x11
export WAYLAND_DISPLAY=
export XDG_RUNTIME_DIR="$OUT/runtime"
export LIBGL_ALWAYS_SOFTWARE=1
export MESA_LOADER_DRIVER_OVERRIDE=llvmpipe
export GIO_USE_VFS=local
export NO_AT_BRIDGE=1

cleanup() {
  if [[ -n "${APP_PID:-}" ]] && kill -0 "$APP_PID" >/dev/null 2>&1; then kill "$APP_PID" >/dev/null 2>&1 || true; fi
  if [[ -n "${XVFB_PID:-}" ]] && kill -0 "$XVFB_PID" >/dev/null 2>&1; then kill "$XVFB_PID" >/dev/null 2>&1 || true; fi
}
trap cleanup EXIT

"$XVFB_BIN" "$DISPLAY_ID" -screen 0 1440x1000x24 -nolisten tcp >"$OUT/logs/xvfb.log" 2>&1 &
XVFB_PID=$!
sleep 1
if ! kill -0 "$XVFB_PID" >/dev/null 2>&1; then
  log "Xvfb $DISPLAY_ID did not stay running; checking for an existing controlled display"
  XVFB_PID=
  if "$XDOTOOL_BIN" getdisplaygeometry >"$OUT/logs/display-existing.txt" 2>&1; then
    log "reusing existing Xvfb $DISPLAY_ID session"
  else
    log "failed to start or reuse Xvfb :77"
    exit 1
  fi
fi

log "building desktop binary"
run_logged "$REPO_ROOT/desktop-go/scripts/build.sh" build ./cmd/hermes-desktop

log "baseline dashboard status"
timeout 20 hermes dashboard --status >"$OUT/logs/dashboard-status-before.txt" 2>&1 || true

log "launching Hermes Desktop on Xvfb :77"
"$BIN" >"$OUT/logs/hermes-desktop.log" 2>&1 &
APP_PID=$!

for _ in {1..30}; do
  if "$WMCTRL_BIN" -lx >"$OUT/logs/windows.txt" 2>&1 && grep -qi 'Hermes Desktop\|hermes-desktop' "$OUT/logs/windows.txt"; then
    break
  fi
  sleep 0.5
done

APP_WINDOW=$($XDOTOOL_BIN search --name 'Hermes Desktop' 2>/dev/null | tail -1 || true)
if [[ -n "$APP_WINDOW" ]]; then
  "$XDOTOOL_BIN" windowfocus "$APP_WINDOW" || true
fi

capture() {
  local name=$1
  "$SCROT_BIN" "$OUT/screenshots/$name"
  log "captured $OUT/screenshots/$name"
}

capture_check() {
  local check=$1 file=$2 note=${3:-}
  if capture "$file" && [[ -s "$OUT/screenshots/$file" ]]; then
    record_check "$check" pass "screenshots/$file" "$note"
  else
    record_check "$check" fail "screenshots/$file" "screenshot capture failed or produced an empty file"
    return 1
  fi
}

write_report() {
  local requested_status=${1:-auto}
  python3 - "$OUT" "$DISPLAY_ID" "$BIN" "$requested_status" <<'PY'
import json, pathlib, sys
out = pathlib.Path(sys.argv[1])
display, binary, requested = sys.argv[2:5]
checks = []
checks_file = out / "checks.jsonl"
if checks_file.exists():
    for line in checks_file.read_text(encoding="utf-8").splitlines():
        if line.strip():
            checks.append(json.loads(line))
if requested == "auto":
    statuses = {c.get("status") for c in checks}
    status = "fail" if "fail" in statuses else "blocked" if "blocked" in statuses else "pass"
else:
    status = requested
report = {
    "status": status,
    "display": display,
    "binary": binary,
    "checks": checks,
    "artifacts": {
        "screenshots_dir": "screenshots",
        "checks_jsonl": "checks.jsonl",
    },
    "logs": {
        "harness": "logs/harness.log",
        "desktop": "logs/hermes-desktop.log",
        "dashboard_before": "logs/dashboard-status-before.txt",
        "dashboard_after": "logs/dashboard-status-after.txt",
        "processes": "logs/processes.txt",
        "windows": "logs/windows-final.txt",
        "xvfb": "logs/xvfb.log",
    },
}
(out / "report.json").write_text(json.dumps(report, indent=2, sort_keys=True) + "\n", encoding="utf-8")
PY
  log "wrote structured report $OUT/report.json"
}

capture_check launch step-01-launch.png "app window launched under controlled display"

# Click Pincher for MCP observability, return to Chat, type a deterministic MCP
# compression prompt, click Send, then capture each state for visual verification.
"$XDOTOOL_BIN" mousemove 58 626 click 1
sleep 0.8
capture_check pincher_nav step-02-pincher.png "clicked Pincher/MCP observability navigation"

"$XDOTOOL_BIN" mousemove 58 256 click 1
sleep 0.5
if [[ -n "$APP_WINDOW" ]]; then
  "$XDOTOOL_BIN" windowfocus "$APP_WINDOW" || true
fi
"$XDOTOOL_BIN" mousemove 650 876 click 1
"$XDOTOOL_BIN" key ctrl+a
"$XDOTOOL_BIN" type --delay 20 'what is the pincher mcp compression status?'
sleep 0.5
capture_check chat_input_typed step-03-chat-typed.png "typed deterministic compression-status prompt before sending"

"$XDOTOOL_BIN" mousemove 988 876 click 1
sleep 1
capture_check chat_send_result step-04-send-result.png "clicked Send and captured resulting UI state"

log "post-click dashboard status"
timeout 20 hermes dashboard --status >"$OUT/logs/dashboard-status-after.txt" 2>&1 || true
ps aux | grep -E '[h]ermes-desktop|[h]ermes dashboard|[X]vfb' >"$OUT/logs/processes.txt" || true
"$WMCTRL_BIN" -lx >"$OUT/logs/windows-final.txt" 2>&1 || true
write_report auto

log "dogfood evidence: $OUT"
