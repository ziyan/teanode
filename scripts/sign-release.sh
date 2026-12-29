#!/usr/bin/env bash
#
# Sign a published release, so that servers install it.
#
#     RELEASE_SIGNING_KEY=<private key file> scripts/sign-release.sh [version]
#
# Without a version it is the newest release. The release is built a second time
# from its tag, away from the place that published it, and is signed only when
# both builds have the same checksums. REBUILD_COMMAND, given the version and the
# commit, may do that build on another machine; it prints the checksums.
#
# The key is kept off GitHub. Losing it means that every server has to be moved
# to a new one by hand.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

readonly REPOSITORY="${REPOSITORY:-ziyan/teanode}"
readonly PUBLIC_KEY="internal/upgrade/keys/teanode-releases-ed25519-public.pem"

if [[ ! -r "${RELEASE_SIGNING_KEY:-}" ]]; then
  echo "ERROR: RELEASE_SIGNING_KEY does not name a private key file" >&2
  exit 1
fi
if ! openssl pkey -in "${RELEASE_SIGNING_KEY}" -pubout | cmp -s - "${PUBLIC_KEY}"; then
  echo "ERROR: that key does not belong to ${PUBLIC_KEY}" >&2
  exit 1
fi

version="${1:-$(gh release view --repo "${REPOSITORY}" --json tagName --jq .tagName)}"
version="${version#v}"

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

if gh release view "v${version}" --repo "${REPOSITORY}" --json assets --jq '.assets[].name' | grep -qx SHA256SUMS.sig; then
  echo "v${version} is signed already"
  exit 0
fi

git fetch --quiet origin main "refs/tags/v${version}:refs/tags/v${version}"
commit="$(git rev-parse "v${version}^{commit}")"
if ! git merge-base --is-ancestor "${commit}" origin/main; then
  echo "ERROR: v${version} is not on main" >&2
  exit 1
fi

rebuild() {
  git clone --quiet --no-checkout . "${work}/source"
  git -C "${work}/source" checkout --quiet "$2"
  (
    cd "${work}/source"
    (cd web && npm ci --no-audit --no-fund && npm run build) >&2
    .github/scripts/release.sh "$1" "${work}/dist" >&2
  )
  cat "${work}/dist/SHA256SUMS"
}

echo "building v${version} (${commit}) a second time"
"${REBUILD_COMMAND:-rebuild}" "${version}" "${commit}" > "${work}/rebuilt"
gh release download "v${version}" --repo "${REPOSITORY}" --pattern SHA256SUMS --dir "${work}"

if ! diff "${work}/SHA256SUMS" "${work}/rebuilt" >&2; then
  echo "ERROR: v${version} as published is not what its source builds; it is not signed" >&2
  exit 1
fi

# The same text as signedText in internal/upgrade/signature.go.
{ printf 'teanode release %s\n' "${version}"; cat "${work}/SHA256SUMS"; } > "${work}/text"
openssl pkeyutl -sign -rawin -inkey "${RELEASE_SIGNING_KEY}" -in "${work}/text" -out "${work}/signature"
openssl pkeyutl -verify -rawin -pubin -inkey "${PUBLIC_KEY}" -in "${work}/text" -sigfile "${work}/signature"
base64 -w0 "${work}/signature" > "${work}/SHA256SUMS.sig"
gh release upload "v${version}" --repo "${REPOSITORY}" "${work}/SHA256SUMS.sig"
echo "signed v${version}"
