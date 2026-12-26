#!/bin/sh
# Takes the measurements that one chapter quotes:  sh measure.sh 01
# It builds the system as it was at the end of that chapter, so a later chapter
# can't change an earlier one's numbers. The output goes to out/ch01/.
set -eu
chapter=${1:?name a chapter, such as 01}
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(cd "$here/../.." && node scripts/assemble-disputes.mjs --through "$chapter" "$tmp/system")
cp -R "$here/_measure/ch$chapter" "$tmp/system/measure"
mkdir -p "$here/out/ch$chapter"
cd "$tmp/system"
OUT="$here/out/ch$chapter" sh measure/run.sh
