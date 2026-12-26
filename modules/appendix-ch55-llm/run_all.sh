#!/bin/sh
# Writes every output the chapter prints into results/.
set -e
cd "$(dirname "$0")"
mkdir -p results
go build -o /tmp/disputesummary-$$ .
for demo in same shape repair eval compare grade search usage cache budget stream inject mask fail outage drift; do
	/tmp/disputesummary-$$ $demo > results/$demo.txt
done
rm /tmp/disputesummary-$$
