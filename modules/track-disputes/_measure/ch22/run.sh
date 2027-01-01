#!/bin/sh
# Takes the measurements of chapter 22. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It takes about a minute.
# PostgreSQL has to be installed.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export TMPDIR="$tmp"

if [ "$(uname)" = Darwin ]; then
  machine="$(sysctl -n machdep.cpu.brand_string), $(sysctl -n hw.ncpu) cores, macOS $(sw_vers -productVersion)"
else
  machine="$(uname -sm), $(getconf _NPROCESSORS_ONLN) cores"
fi

postgres=$(go run ./measure/look version)

# save <name> <command...> runs the command and keeps what it printed.
save() {
  name=$1
  shift
  {
    echo "machine: $machine"
    echo "go:      $(go version | cut -d' ' -f3)"
    echo "pg:      $postgres"
    echo "date:    $(date +%Y-%m-%d)"
    echo "load:    $(uptime | sed 's/.*averages*: *//' | cut -d' ' -f1 | tr -d ',') in the minute before (other programs were running too)"
    echo "command: $*"
    echo
  } > "$tmp/$name"
  if ! "$@" >> "$tmp/$name" 2>&1; then
    cat "$tmp/$name"
    exit 1
  fi
  mv "$tmp/$name" "$OUT/$name"
  echo "$OUT/$name"
}

# ONLY="kills line" takes just those.
for scene in ${ONLY:-kills line look week}; do
  case $scene in
    # A test of the whole program, with a clock that we can set. Only what it says.
    week) save week.txt sh -c "go test -count=1 -v -run TestOneWeek ./cmd/disputesd | sed -n 's/.*step22_5_test.go:[0-9]*: //p'" ;;
    *) save "$scene.txt" go run "./measure/$scene" ;;
  esac
done
