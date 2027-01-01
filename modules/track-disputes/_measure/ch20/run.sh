#!/bin/sh
# Takes the measurements of chapter 20. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It takes about two minutes.
# The broker is a Go module. PostgreSQL has to be installed, as for the tests.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export TMPDIR="$tmp"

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
    echo "nats:    $(go list -m -f '{{.Version}}' github.com/nats-io/nats-server/v2) (server), $(go list -m -f '{{.Version}}' github.com/nats-io/nats.go) (client)"
    echo "date:    $(date +%Y-%m-%d)"
    echo "load:    $(uptime | sed 's/.*averages*: *//' | cut -d' ' -f1 | tr -d ',') in the minute before (other programs were running too)"
    echo "command: $*" | sed "s#$tmp/##g"
    echo
  } > "$tmp/$name"
  if ! "$@" >> "$tmp/$name" 2>&1; then
    cat "$tmp/$name"
    exit 1
  fi
  mv "$tmp/$name" "$OUT/$name"
  echo "$OUT/$name"
}

# The program's own list of routes, in a package that the measurement can use.
sed -e 's/^package main/package feed/' -e 's/boardRoutes/Routes/g' cmd/disputesd/boardnews.go > measure/feed/routes.go

# ONLY="stale" takes just that one.
for name in ${ONLY:-stale change}; do
  save "$name.txt" go run "./measure/$name"
done
