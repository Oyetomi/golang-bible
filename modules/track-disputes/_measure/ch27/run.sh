#!/bin/sh
# Takes the measurements of chapter 27. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It takes about two minutes.
# PostgreSQL has to be installed.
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

# ONLY="kills away" takes just those.
for scene in ${ONLY:-quote month kills away crowd}; do
  case $scene in
    quote | month) save "$scene.txt" go run ./measure/session "$scene" ;;
    kills)
      go build -o "$tmp/kills.bin" ./measure/kills
      save kills.txt "$tmp/kills.bin"
      ;;
    *)
      # These two run on the simulated clock of testing/synctest, so they need a test, and
      # rates.go belongs to the program.
      cp "measure/clock/${scene}_test.go" cmd/statements/
      save "$scene.txt" go test -count=1 -run "TestMeasure" -v "./cmd/statements"
      rm "cmd/statements/${scene}_test.go"
      grep -vE '^(=== |--- |PASS|ok )' "$OUT/$scene.txt" > "$tmp/clean" && mv "$tmp/clean" "$OUT/$scene.txt"
      ;;
  esac
done
