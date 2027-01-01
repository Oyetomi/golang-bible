#!/bin/sh
# Takes the measurements of chapter 25. measure.sh runs it inside a copy of the system
# and says in OUT where the output goes. It takes about six minutes, and needs PostgreSQL's
# programs on this computer, because the exam kills a database of its own.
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
    echo "nats:    $(go list -m -f '{{.Version}}' github.com/nats-io/nats-server/v2) (server), $(go list -m -f '{{.Version}}' github.com/nats-io/nats.go) (client)"
    echo "date:    $(date +%Y-%m-%d)"
    echo "load:    $(uptime | sed 's/.*averages*: *//' | cut -d' ' -f1 | tr -d ',') in the minute before (other programs were running too)"
    echo "command: $*"
    echo
  } > "$tmp/$name"
  # Two of them are meant to fail. What the parts wrote into their logs isn't kept.
  "$@" 2>&1 | sed -e '/the last words of/,$d' -e 's/^        //' -e 's/^    [a-z0-9_]*_test.go:[0-9]*: *//' >> "$tmp/$name"
  mv "$tmp/$name" "$OUT/$name"
  echo "$OUT/$name"
}

go test -c -o "$tmp/exam" ./cmd/disputesd
cd cmd/disputesd
exam() { "$tmp/exam" -test.v "$@"; }

for name in ${ONLY:-exam-1 exam-2 exam-3 hasty lostdisk repaired}; do
  case $name in
  exam-*) save "$name.txt" exam -test.run 'TestExam$' -exam 60s -seed "${name#exam-}" ;;
  hasty) save hasty.txt exam -test.run 'TestExam$' -hasty ;;
  lostdisk) save lostdisk.txt exam -test.run 'TestLostDisk$' -norepair ;;
  repaired) save repaired.txt exam -test.run 'TestLostDisk$' ;;
  esac
done
