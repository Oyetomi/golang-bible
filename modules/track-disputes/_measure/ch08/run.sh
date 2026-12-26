#!/bin/sh
# Takes the measurements of chapter 8. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It needs PostgreSQL 15 or later and
# takes about four minutes.
#
# Three of them compare with the program of chapter 5, so that one is put together too.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
before="$tmp/before"
(cd "$OUT/../../../.." && node scripts/assemble-disputes.mjs --through 05 "$before") > "$tmp/assembled"
mkdir "$before/measure"
cp -R measure/request "$before/measure/request"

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
    echo "command: $*" | sed "s|$before|(the program of chapter 5)|"
    echo
  } > "$tmp/$name"
  if ! "$@" >> "$tmp/$name" 2>&1; then
    cat "$tmp/$name"
    exit 1
  fi
  mv "$tmp/$name" "$OUT/$name"
  echo "$OUT/$name"
}

# ONLY="show wrong" takes just those.
for name in ${ONLY:-show session wrong cost}; do
  case $name in
    show) save show.txt go run ./measure/show ;;
    *) save "$name.txt" go run "./measure/$name" -before "$before" ;;
  esac
done
