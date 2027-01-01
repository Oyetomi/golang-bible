#!/bin/sh
# Takes the measurements of chapter 24. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It needs PostgreSQL 15 or later and
# takes about three minutes. The server is internal/pgtest's: it never waits for the
# disk, so these numbers are about reading and about size, not about safe commits.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ "$(uname)" = Darwin ]; then
  machine="$(sysctl -n machdep.cpu.brand_string), $(sysctl -n hw.ncpu) cores, macOS $(sw_vers -productVersion)"
else
  machine="$(uname -sm), $(getconf _NPROCESSORS_ONLN) cores"
fi

# postgres says which PostgreSQL internal/pgtest finds.
postgres() {
  for dir in /opt/homebrew/opt/postgresql@*/bin /usr/lib/postgresql/*/bin; do
    if [ -x "$dir/postgres" ]; then "$dir/postgres" --version; fi
  done | sort -t ' ' -k 3 -n | tail -1
}

# save <name> <command...> runs the command and keeps what it printed.
save() {
  name=$1
  shift
  {
    echo "machine: $machine"
    echo "go:      $(go version | cut -d' ' -f3)"
    echo "server:  $(postgres)"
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

# ONLY="load size" takes just those.
for name in ${ONLY:-rebuild conflict table unique global old stale race load size questions archiveq}; do
  case $name in
    rebuild | conflict | table | unique | global | old | stale) save "$name.txt" go run ./measure/show "$name" ;;
    archiveq) save "archive.txt" go run ./measure/archiveq ;;
    *) save "$name.txt" go run "./measure/$name" ;;
  esac
done
