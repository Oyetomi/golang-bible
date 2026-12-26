#!/bin/sh
# Takes the measurements of chapter 21. measure.sh runs it inside a copy of the system
# and says in OUT where the output goes. It takes about ten minutes, and needs about
# 2 GB of free disk and PostgreSQL 15 or later. The broker is a Go module.
#
# DUCKDB=/path/to/duckdb asks DuckDB the same question. Without it, that part is left out.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export TMPDIR="$tmp"
export ARCHIVE="$tmp/archive"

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
    echo "nats:    $(go list -m -f '{{.Version}}' github.com/nats-io/nats-server/v2) (server), $(go list -m -f '{{.Version}}' github.com/nats-io/nats.go) (client)"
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

# ONLY="writer kill" takes just those. questions needs the archive that size makes.
for name in ${ONLY:-size questions writer kill erase}; do
  save "$name.txt" go run "./measure/$name"
done
