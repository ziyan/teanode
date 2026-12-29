#!/usr/bin/env bash
# Prints what to give "go test" for one group of the server's tests, for CI to
# run the groups side by side:
#
#   go test $(scripts/test-group.bash agent|database|api-1|api-2|commands|rest)
#
# The named groups are the packages that take the longest; api-1 and api-2 are
# every other test of one package. "rest" is every package of the module that
# no other group names, so that a new one is always tested.
set -euo pipefail
cd "$(dirname "$0")/.."

MODULE="$(go list -m)"
API="${MODULE}/internal/api/v1api/apigraph"

# half prints one half of the API's tests, by their place in the list.
half() {
    local NAMES
    NAMES="$(go test -mod=vendor -race -list '^(Test|Example|Fuzz)' "${API}" | grep -E '^(Test|Example|Fuzz)' | awk -v rest="$1" 'NR % 2 == rest' | paste -sd '|')"
    echo "-run=^(${NAMES:?no tests listed})\$ ${API}"
}

GROUP="${1:?usage: test-group.bash agent|database|api-1|api-2|commands|rest}"
case "${GROUP}" in
agent) echo "${MODULE}/internal/agent" ;;
database) echo "${MODULE}/internal/db" ;;
api-1) half 1 ;;
api-2) half 0 ;;
commands) echo "${MODULE}/internal/cmd" ;;
rest) go list -mod=vendor ./cmd/... ./internal/... | grep -vxF -e "${MODULE}/internal/agent" -e "${MODULE}/internal/db" -e "${API}" -e "${MODULE}/internal/cmd" ;;
*)
    echo "no such group: ${GROUP}" >&2
    exit 1
    ;;
esac
