#!/bin/sh
set -eu
for f in *.md; do
  echo "$f ${x:-y}" 'lit'
done
if [ -n "$1" ]; then
  n=$(wc -l < "$1") # c
  printf '%s\n' "$n"
fi
run() { exit 2; }
export A=1
