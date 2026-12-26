#!/bin/sh
# Takes every measurement that chapter 7 quotes. It needs Go and git, and about a
# minute. From modules/track-disputes run:  sh measure.sh 07
# These programs are a module of their own and don't use the disputes service, so
# "sh _measure/ch07/run.sh" does the same.
set -eu
cd "$(dirname "$0")"
OUT=${OUT:-$(cd ../.. && pwd)/out/ch07}
mkdir -p "$OUT"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ "$(uname)" = Darwin ]; then
  machine="$(sysctl -n machdep.cpu.brand_string), $(sysctl -n hw.ncpu) cores, macOS $(sw_vers -productVersion)"
else
  machine="$(uname -sm), $(getconf _NPROCESSORS_ONLN) cores"
fi

# save <name> <wanted exit status> <command...> runs the command and keeps what it printed.
save() {
  name=$1
  wanted=$2
  shift 2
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
  if [ "$status" -ne "$wanted" ]; then
    cat "$tmp/$name"
    echo "$name: exit status $status, want $wanted"
    exit 1
  fi
  mv "$tmp/$name" "$OUT/$name"
  echo "$OUT/$name"
}

save same.txt 0 go test ./same -count=1 -v -run TestSame
save lines.txt 0 go run ./count
save changes.txt 0 go run ./changes
save speed.txt 0 go run ./speed -runs 5 -n 5000
save rules-form.txt 1 go test ./core -count=1 -v -version form # the form breaks 7 rules
save rules-actions.txt 0 go test ./core -count=1 -v -version actions
