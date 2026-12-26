#!/bin/sh
# Takes the measurements of chapter 2. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. The changes in measure/rename
# need about a minute, and everything else a few seconds.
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
    echo "command: $*" | sed "s|$tmp|\$tmp|g"
    echo
  } > "$tmp/$name"
  if ! "$@" >> "$tmp/$name" 2>&1; then
    cat "$tmp/$name"
    exit 1
  fi
  mv "$tmp/$name" "$OUT/$name"
  echo "$OUT/$name"
}

# The program at the end of chapter 1, to compare with.
(cd "$OUT/../../../.." && node scripts/assemble-disputes.mjs --through 01 "$tmp/before" > /dev/null)
# The other kind of server interface, which this chapter doesn't use.
go tool -modfile=tools.mod oapi-codegen -config measure/strict/oapi-codegen.yaml api/openapi.yaml

save wire.txt go run ./measure/wire -before "$tmp/before"
save session.txt go run ./measure/session
save strict.txt go run ./measure/strict
save four.txt go tool -modfile=tools.mod oapi-codegen -config measure/four/config.yaml measure/four/note.yaml
save four-nullable.txt go tool -modfile=tools.mod oapi-codegen -config measure/four/nullable.yaml measure/four/note.yaml
save changes.txt go run ./measure/changes
save mapping.txt go run ./measure/mapping -runs 20
save rename.txt go run ./measure/rename -before "$tmp/before"
