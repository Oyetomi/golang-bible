#!/bin/sh
# Takes the measurements of chapter 14. measure.sh runs it inside a copy of the
# system as the chapter leaves it, and says in OUT where the output goes.
#
# At the end of the chapter the old fee code is gone. So this first goes back to
# the moment before the last step, when the old and the new code ran side by side.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
steps=$(cd "$OUT/../../../../exercises/disputes" && pwd)
for step in "$steps"/14-[1-4]-*; do
  for part in given starter tests reference; do
    if [ -d "$step/$part" ]; then cp -R "$step/$part/." .; fi
  done
done
find . -name '*_test.go' -path './internal/fees/*' -exec rm {} +

# Stage one is the first draft that the reader gets in step 3. Stage two is the
# finished code without the rounding that Harbour Hotels relies on. Forgot is the
# finished code with a mistake: no second round.
types=measure/stages/types.go.txt
mkdir -p measure/stages/one measure/stages/two measure/stages/forgot
sed 's/^package fees/package one/' "$steps"/14-3-*/starter/internal/fees/rules.go > measure/stages/one/rules.go
{ echo "package one"; echo; cat $types; } > measure/stages/one/types.go
sed -e 's/^package fees/package two/' -e '/"rounded down to 5 cents"/d' \
  -e 's|d.AmountCents\*35/10_000)|(d.AmountCents*35+5_000)/10_000)|' internal/fees/rules.go > measure/stages/two/rules.go
{ echo "package two"; echo; cat $types; } > measure/stages/two/types.go
[ "$(diff internal/fees/rules.go measure/stages/two/rules.go | grep -c '^<')" = 3 ] || { echo "stage two isn't what it should be"; exit 1; }
sed -e 's/^package fees/package forgot/' -e 's/if d.Round > 1 {/if d.Round > 99 {/' internal/fees/rules.go > measure/stages/forgot/rules.go
sed 's/^package fees/package forgot/' internal/fees/decisions.go > measure/stages/forgot/decisions.go
{ echo "package forgot"; echo; cat $types; } > measure/stages/forgot/types.go
grep -q 'd.Round > 99' measure/stages/forgot/rules.go || { echo "the forgetful stage isn't what it should be"; exit 1; }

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

# How much of the old code do the three real nights run, and how much do the
# made-up ones? This comes first, because the next step adds a file to it.
coverage() {
  for test in TestRecording TestEdges; do
    echo "go test -cover -run $test ./legacy/fees"
    go test -count=1 -cover -run $test ./legacy/fees
  done
}
save cover.txt coverage

# The nights that the reader makes up in step 1 are test code. Notice needs them.
sed 's/^func edges()/func Edges()/; s/^\/\/ edges returns/\/\/ Edges returns/' "$steps"/14-1-*/reference/legacy/fees/edges_test.go > legacy/fees/edges.go

save show.txt go run ./measure/show
save compare.txt go run ./measure/compare
save notice.txt go run ./measure/notice
save cost.txt go run ./measure/cost -runs 9
