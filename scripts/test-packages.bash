#!/usr/bin/env bash
# Prints the Go packages of one group of the server's tests, for CI to run the
# groups side by side:
#
#   scripts/test-packages.bash agent|database|api|commands|rest
#
# The four named groups are the packages that take the longest. "rest" is every
# package of the module that no other group names, so that a new one is always
# tested.
set -euo pipefail
cd "$(dirname "$0")/.."

MODULE="$(go list -m)"
declare -A GROUPS_OF_PACKAGES=(
    [agent]="internal/agent"
    [database]="internal/db"
    [api]="internal/api/v1api/apigraph"
    [commands]="internal/cmd internal/computer"
)

GROUP="${1:?usage: test-packages.bash agent|database|api|commands|rest}"
if [[ "${GROUP}" != "rest" ]]; then
    for PACKAGE in ${GROUPS_OF_PACKAGES[${GROUP}]:?no such group}; do
        go list -mod=vendor "./${PACKAGE}"
    done
    exit 0
fi

NAMED="$(for PACKAGES in "${GROUPS_OF_PACKAGES[@]}"; do printf "${MODULE}/%s\n" ${PACKAGES}; done)"
go list -mod=vendor ./cmd/... ./internal/... | grep -vxF "${NAMED}"
