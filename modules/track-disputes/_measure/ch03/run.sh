#!/bin/sh
# Takes the measurements of chapter 3. measure.sh runs it inside a copy of the
# system and says in OUT where the output goes. It needs PostgreSQL 15 or later and
# takes about eight minutes; half of that is sqlc, built five times.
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

# ONLY="killed cost" takes just those.
for name in ${ONLY:-commit refusals null times restart ready lines killed nolock renamed statuses startup cost generator}; do
  case $name in
    commit | refusals | null | times | restart | ready) save "$name.txt" go run ./measure/show "$name" ;;
    lines) save lines.txt wc -l measure/renamed/byhand/store.go internal/disputes/pgstore/pgstore.go internal/disputes/pgstore/queries.sql internal/disputes/pgstore/db/db.go internal/disputes/pgstore/db/models.go internal/disputes/pgstore/db/queries.sql.go ;;
    *) save "$name.txt" go run "./measure/$name" ;;
  esac
done
