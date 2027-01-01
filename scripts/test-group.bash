#!/usr/bin/env bash
# Print the packages for one server test job. Each package runs as a whole.
#   go test $(scripts/test-group.bash agent|database|api-1|api-2|commands|rest)
set -euo pipefail
cd "$(dirname "$0")/.."

GROUP="${1:?usage: test-group.bash agent|database|api-1|api-2|commands|rest}"
case "$GROUP" in
agent|database|api-1|api-2|commands|rest) ;;
*) echo "no such group: $GROUP" >&2; exit 1 ;;
esac

# Keep each package in one group, including new areas. The execution plan
# records the package times used to balance the four groups that share work.
MODULE="$(go list -m)"
go list -mod=vendor ./cmd/... ./internal/... |
    awk -v module="$MODULE/" -v selected="$GROUP" '
        function inTree(path, root) { return path == root || index(path, root "/") == 1 }
        function group(path) {
            if (path == "internal/agent") return "agent"
            if (path == "internal/db") return "database"
            if (path == api || path == api "/passwords" || path == api "/chat" ||
                path == api "/contacts" || path == api "/photos") return "api-1"
            if (inTree(path, api)) return "api-2"
            if (inTree(path, "internal/cmd") || inTree(path, "internal/agent/tools") ||
                path == "internal/computer") return "commands"
            return "rest"
        }
        BEGIN { api = "internal/api/v1api/apigraph" }
        {
            path = substr($0, length(module) + 1)
            if (group(path) != selected) next
            # Start the longest package early so it can overlap the shorter ones.
            if (path == api "/passwords" || path == api "/location" ||
                path == "internal/computer" || path == "internal/photo") print
            else packages[++packageCount] = $0
        }
        END { for (number = 1; number <= packageCount; number++) print packages[number] }
    '
