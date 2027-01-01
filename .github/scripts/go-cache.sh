#!/usr/bin/env bash
set -euo pipefail

operation=$1
kind=$2
directories=("$HOME/.cache/go-build")
if [[ $kind == lint ]]; then
    directories+=("$HOME/.cache/golangci-lint")
elif [[ $kind != race ]]; then
    exit 1
fi

case $operation in
    key)
        read -r week day < <(date -u '+%G-W%V %u')
        prefix="go-$kind-$RUNNER_OS-$(go env GOVERSION)"
        if [[ $kind == lint ]]; then
            version=$(awk '$1 == "GOLANGCI_LINT_VERSION" {print $3}' Makefile)
            prefix="$prefix-${version:?missing linter version}"
        elif ((day <= 3)); then
            week="$week-1"
        else
            week="$week-2"
        fi
        echo "prefix=$prefix-" >> "$GITHUB_OUTPUT"
        echo "key=$prefix-$week" >> "$GITHUB_OUTPUT"
        ;;
    prepare)
        # Both tools mark reads at most once an hour and may evict files over five days old.
        for directory in "${directories[@]}"; do
            if [[ -d $directory ]]; then
                find "$directory" -type f -exec touch -d '2 hours ago' {} +
            fi
        done
        touch -d '1 hour ago' "$RUNNER_TEMP/go-cache-start"
        ;;
    trim)
        # Link only files read or written by this job into the directories to save.
        for directory in "${directories[@]}"; do
            [[ -d $directory ]] || continue
            mv "$directory" "$directory.previous"
            mkdir "$directory"
            (cd "$directory.previous" && find . -type f -newer "$RUNNER_TEMP/go-cache-start" -print0 |
                xargs -0 -r cp -al --parents -t "$directory")
        done
        ;;
    *) exit 1 ;;
esac
