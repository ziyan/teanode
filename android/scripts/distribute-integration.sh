#!/usr/bin/env bash
# Rebuilds the integration branch (main and every open pull request), pushes
# it, and sends its Android build to the testers, so testers always have
# every change still in review.
#
#   android/scripts/distribute-integration.sh "What changed in this build"
#
# Works in its own clone, INTEGRATION_DIRECTORY (default
# ~/.cache/claude-tmp/teanode-integration), never in a checkout somebody is
# editing. A pull request that does not merge cleanly is left out and named.
set -euo pipefail

RELEASE_NOTES="${1:?usage: distribute-integration.sh \"release notes\"}"
INTEGRATION_DIRECTORY="${INTEGRATION_DIRECTORY:-${HOME}/.cache/claude-tmp/teanode-integration}"
REPOSITORY="${REPOSITORY:-git@github.com:ziyan/teanode.git}"

# Resolve relative paths before changing to the integration checkout.
executable() {
    local program
    if ! program="$(type -P -- "$1")" || [[ ! -f "$program" || ! -x "$program" ]]; then
        echo "integration: cannot run $1, install it or set $2 to its executable" >&2
        return 1
    fi
    if [[ "$program" != /* ]]; then
        program="$PWD/$program"
    fi
    printf '%s\n' "$program"
}

# Gradle signs local builds itself.
if [[ -n "${UNSIGNED_APK_COMMAND:-}" ]]; then
    APKSIGNER="$(executable "${APKSIGNER:-apksigner}" APKSIGNER)"
    export APKSIGNER
fi
FIREBASE_BINARY="$(executable "${FIREBASE_BINARY:-firebase}" FIREBASE_BINARY)"
export FIREBASE_BINARY

if [[ ! -d "${INTEGRATION_DIRECTORY}/.git" ]]; then
    git clone -q "${REPOSITORY}" "${INTEGRATION_DIRECTORY}"
fi
cd "${INTEGRATION_DIRECTORY}"
git fetch -q origin --prune
git checkout -q -B integration origin/main
LEFT_OUT=()
for BRANCH in $(gh pr list --state open --base main --limit 200 --json headRefName --jq '.[].headRefName'); do
    if git merge -q --no-edit "origin/${BRANCH}" > /dev/null 2>&1; then
        echo "integration: merged ${BRANCH}"
    else
        git merge --abort
        LEFT_OUT+=("${BRANCH}")
    fi
done
git push -q -f origin integration
if (( ${#LEFT_OUT[@]} > 0 )); then
    echo "integration: left out, they do not merge cleanly: ${LEFT_OUT[*]}" >&2
fi
android/scripts/distribute.sh "${RELEASE_NOTES}"
echo "integration: sent from integration $(git rev-parse --short HEAD)"
