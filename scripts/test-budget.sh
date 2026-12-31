#!/bin/sh
# Let the runners finish their cleanup. A test failure takes priority over time.
set -eu
limit=$1
shift
case "$limit" in
    ''|*[!0-9]*) echo "TEST_BUDGET_SECONDS must be a whole number" >&2; exit 2 ;;
esac
start=$(date +%s)
result=0
"$@" || result=$?
elapsed=$(( $(date +%s) - start ))
echo "Test suite took ${elapsed}s (budget ${limit}s)"
if [ "$result" -ne 0 ]; then
    exit "$result"
fi
if [ "$elapsed" -gt "$limit" ]; then
    echo "Test suite exceeded its time budget" >&2
    exit 1
fi
