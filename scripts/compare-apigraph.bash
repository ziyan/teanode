#!/usr/bin/env bash
# Capture on the base and candidate at the same checkout path, then compare.
set -euo pipefail
export LC_ALL=C

case "${1:-}:$#" in
    capture:2)
        mkdir -- "$2"
        destination=$(cd -- "$2" && pwd -P)
        make generate
        TEANODE_SCHEMA_SNAPSHOT_PATH="$destination/schema.jsonl" \
            go test -count=1 -run '^TestSchemaIntrospectionSnapshot$' ./internal/api/v1api/apigraph
        test -s "$destination/schema.jsonl"
        # Keep repeated names when tests live in different packages.
        go test -count=1 -list '^Test' ./internal/api/v1api/apigraph/... |
            grep '^Test[^[:space:]]*$' | sort > "$destination/tests.partial"
        mv "$destination/tests.partial" "$destination/tests"
        ;;
    compare:3)
        for directory in "$2" "$3"; do
            for file in schema.jsonl tests; do
                if [[ ! -s "$directory/$file" ]]; then
                    echo "Missing or empty $directory/$file" >&2
                    exit 1
                fi
            done
        done
        cmp "$2/schema.jsonl" "$3/schema.jsonl"
        diff -u "$2/tests" "$3/tests"
        ;;
    *)
        echo "Usage: $0 capture NEW_DIRECTORY | compare BASE CANDIDATE" >&2
        exit 2
        ;;
esac
