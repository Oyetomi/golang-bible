#!/bin/sh
# Takes the measurements of chapter 18. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It takes about twelve minutes.
# The broker is a Go module. The part called rows needs the programs of PostgreSQL 15 or later.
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

# ONLY="order rows" takes just those.
for name in ${ONLY:-ways holders lines grow order rows yesterday}; do
  case $name in
    yesterday)
      # The program as it was one chapter earlier, and as it is now.
      (cd "$OUT/../../../.." && node scripts/assemble-disputes.mjs --through 17 "$tmp/before")
      (cd "$tmp/before" && go build -o "$tmp/disputesd-17" ./cmd/disputesd)
      go build -o "$tmp/disputesd-18" ./cmd/disputesd
      save yesterday.txt go run ./measure/yesterday "$tmp/disputesd-17" "$tmp/disputesd-18"
      ;;
    ways | holders | lines | grow) save "$name.txt" go run ./measure/session "$name" ;;
    *) save "$name.txt" go run "./measure/$name" ;;
  esac
done
