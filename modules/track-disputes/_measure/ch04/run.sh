#!/bin/sh
# Takes the measurements of chapter 4. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It needs PostgreSQL 15 or later and
# takes about four minutes.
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

# ONLY="locks slow" takes just those.
for name in ${ONLY:-session stranger policy deadlock isolation breaking lostupdate locks slow archive}; do
  case $name in
    session | stranger | policy | deadlock | isolation | breaking) save "$name.txt" go run ./measure/show "$name" ;;
    *) save "$name.txt" go run "./measure/$name" ;;
  esac
done
