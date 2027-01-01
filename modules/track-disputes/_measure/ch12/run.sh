#!/bin/sh
# Takes the measurements of chapter 12. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It needs PostgreSQL 15 or later and
# takes about five minutes.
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

# The hook is the real one. It lives in a package main, so each program gets a copy.
for name in books price gap show; do cp cmd/disputesd/books.go "measure/$name/books.go"; done

# versions makes the three versions of the program that "graph" compares.
versions() {
  (cd "$OUT/../../../.." && node scripts/assemble-disputes.mjs --through 11 "$tmp/before") > /dev/null
  mkdir "$tmp/now" "$tmp/hurry"
  cp -R api cmd internal go.mod go.sum "$tmp/now"
  cp -R api cmd internal go.mod go.sum "$tmp/hurry"
  cp -R measure/hurry/internal "$tmp/hurry"
}

# ONLY="books price" takes just those.
for name in ${ONLY:-life compiler map graph books price gap pools}; do
  case $name in
    life | compiler | map) save "$name.txt" go run ./measure/show "$name" ;;
    graph)
      versions
      save graph.txt go run ./measure/graph "$tmp/before" "$tmp/now" "$tmp/hurry"
      ;;
    *) save "$name.txt" go run "./measure/$name" ;;
  esac
done
