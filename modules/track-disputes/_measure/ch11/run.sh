#!/bin/sh
# Takes the measurements of chapter 11. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It needs git, and about a minute.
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

save demo.txt go run ./measure/demo
save today.txt go run ./measure/with measure/changes/data/0-today/notices.json
save changes.txt go run ./measure/changes
save finished.txt go run ./measure/finished
save size.txt go run ./measure/size
save twice.txt sh -c 'for i in 1 2 3 4 5; do echo "run $i"; go run ./measure/twice; done'
