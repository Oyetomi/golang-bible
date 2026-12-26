#!/bin/sh
# Takes the measurements of chapter 17. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It takes about nine minutes, and three
# of them are 4,000 kills. The broker is a Go module. PostgreSQL has to be installed.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export TMPDIR="$tmp"

if [ "$(uname)" = Darwin ]; then
  machine="$(sysctl -n machdep.cpu.brand_string), $(sysctl -n hw.ncpu) cores, macOS $(sw_vers -productVersion)"
else
  machine="$(uname -sm), $(getconf _NPROCESSORS_ONLN) cores"
fi

postgres=$(go run ./measure/session version)

# save <name> <command...> runs the command and keeps what it printed.
save() {
  name=$1
  shift
  {
    echo "machine: $machine"
    echo "go:      $(go version | cut -d' ' -f3)"
    echo "nats:    $(go list -m -f '{{.Version}}' github.com/nats-io/nats-server/v2) (server), $(go list -m -f '{{.Version}}' github.com/nats-io/nats.go) (client)"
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

# ONLY="killed cost" takes just those.
for name in ${ONLY:-bookmark trusted window refused vanished killed delay cost size}; do
  case $name in
    bookmark | trusted | window | refused | vanished) save "$name.txt" go run ./measure/session "$name" ;;
    *) save "$name.txt" go run "./measure/$name" ;;
  esac
done
