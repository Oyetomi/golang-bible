#!/bin/sh
# Takes the measurements of chapter 23. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. Finishes in under a minute.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export TMPDIR="$tmp"

if [ "$(uname)" = Darwin ]; then
  machine="$(sysctl -n machdep.cpu.brand_string), $(sysctl -n hw.ncpu) cores, macOS $(sw_vers -productVersion)"
else
  machine="$(uname -sm), $(getconf _NPROCESSORS_ONLN) cores"
fi

save() {
  name=$1
  shift
  {
    echo "machine: $machine"
    echo "go:      $(go version | cut -d' ' -f3)"
    echo "nats:    $(go list -m -f '{{.Version}}' github.com/nats-io/nats-server/v2) (server), $(go list -m -f '{{.Version}}' github.com/nats-io/nats.go) (client)"
    echo "otel:    $(go list -m -f '{{.Version}}' go.opentelemetry.io/otel)"
    echo "prom:    $(go list -m -f '{{.Version}}' github.com/prometheus/client_golang)"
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

save "nightshift.txt" go run ./measure/nightshift
