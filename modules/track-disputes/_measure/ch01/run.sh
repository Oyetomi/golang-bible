#!/bin/sh
# Takes the measurements of chapter 1. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It takes about a minute.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ "$(uname)" = Darwin ]; then
  machine="$(sysctl -n machdep.cpu.brand_string), $(sysctl -n hw.ncpu) cores, macOS $(sw_vers -productVersion)"
else
  machine="$(uname -sm), $(getconf _NPROCESSORS_ONLN) cores"
fi

# save <name> <command...> runs the command and keeps what it printed.
save() {
  name=$1
  shift
  {
    echo "machine: $machine"
    echo "go:      $(go version | cut -d' ' -f3)"
    echo "date:    $(date +%Y-%m-%d)"
    echo "load:    $(uptime | sed 's/.*averages*: *//' | cut -d' ' -f1 | tr -d ',') in the minute before (other programs were running too)"
    echo "command: $*"
    echo
  } > "$tmp/$name"
  status=0
  "$@" >> "$tmp/$name" 2>&1 || status=$?
  if [ "$name" = lost-update-race.txt ]; then
    # The detector prints a warning and ends the program with status 66.
    {
      echo
      echo "warnings from the race detector: $(grep -c 'WARNING: DATA RACE' "$tmp/$name" || true)"
      echo "exit status: $status"
    } >> "$tmp/$name"
  elif [ "$status" -ne 0 ]; then
    cat "$tmp/$name"
    exit "$status"
  fi
  mv "$tmp/$name" "$OUT/$name"
  echo "$OUT/$name"
}

save session.txt go run ./measure/session
save restart.txt go run ./measure/restart
save smoke.txt go run ./measure/smoke -runs 20
save lost-update.txt go run ./measure/lostupdate -runs 5 -tries 20000
save lost-update-race.txt go run -race ./measure/lostupdate -runs 5 -tries 5000
save lost-update-delay.txt go run ./measure/lostupdate -runs 5 -tries 500 -delay 1ms
