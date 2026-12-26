#!/bin/sh
# Takes the measurements of chapter 5. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It needs PostgreSQL 15 or later and
# takes about 25 minutes. Most of that is for hundred, mistakes and flaky, which run
# many whole test programs. ONLY="answers cover" takes just those.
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
  if ! "$@" >> "$tmp/$name" 2>&1; then
    cat "$tmp/$name"
    exit 1
  fi
  mv "$tmp/$name" "$OUT/$name"
  echo "$OUT/$name"
}

for name in ${ONLY:-answers words chain thrice synctime layers hundred mistakes cover flaky}; do
  case $name in
    answers | words | chain | thrice) save "$name.txt" go run ./measure/show "$name" ;;
    synctime) save "$name.txt" go test -count=1 -v ./measure/synctime ;;
    *) save "$name.txt" go run "./measure/$name" ;;
  esac
done
