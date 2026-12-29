#!/usr/bin/env bash
# Builds the signed release of the Android app and sends it to the testers.
#
#   android/scripts/distribute.sh "What changed in this build"
#   android/scripts/distribute.sh --dry-run "What changed in this build"
#
# KEEP_APK names a file a dry run copies the signed APK to.
#
# Needs, in SECRETS_DIRECTORY (default ~/.secrets/teanode-android):
#   teanode-release.jks and store-password.txt  the release key
#   teanode-distribute.json                      a service account allowed to upload
#   google-services.json                         the Firebase app's configuration
# and the Firebase CLI as FIREBASE_BINARY or on PATH.
#
# To build on another machine without giving it the key, set UNSIGNED_APK_COMMAND.
# It is run from the root of the checkout with the build number and the file to
# write the unsigned APK to; the APK is then signed here with apksigner
# (APKSIGNER, or on PATH).
#
# The build number is the minutes since 2026-01-01 (UTC), so each build is newer
# than the last whatever happened to the history: a squash merge shortens the
# commit count, and Android refuses to install a lower number over a higher one.
# After a successful upload, and only then, it publishes {"version","build",
# "installUrl"} as the asset android.json of the GitHub release
# android-update-channel, which servers read to tell the app a newer build
# exists. installUrl is the page of the release just uploaded, where a tester
# taps Download to get that APK. It is never the invite link, which only signs
# a new tester up.
set -euo pipefail

SECRETS_DIRECTORY="${SECRETS_DIRECTORY:-${HOME}/.secrets/teanode-android}"
FIREBASE_BINARY="${FIREBASE_BINARY:-firebase}"
TESTER_GROUP="${TESTER_GROUP:-testers}"
UNSIGNED_APK_COMMAND="${UNSIGNED_APK_COMMAND:-}"
APKSIGNER="${APKSIGNER:-apksigner}"
UPDATE_CHANNEL_RELEASE="android-update-channel"
IS_DRY_RUN=false
if [[ "${1:-}" == "--dry-run" ]]; then
    IS_DRY_RUN=true
    shift
fi
RELEASE_NOTES="${1:-}"
if [[ -z "${RELEASE_NOTES}" ]]; then
    echo "usage: android/scripts/distribute.sh [--dry-run] \"release notes\"" >&2
    exit 1
fi

cd "$(git rev-parse --show-toplevel)"
if [[ -n "$(git status --porcelain --untracked-files=no)" ]]; then
    echo "distribute: commit your changes first, so the build matches a commit" >&2
    exit 1
fi
ACCOUNT_FILE="${SECRETS_DIRECTORY}/teanode-distribute.json"
for REQUIRED_FILE in "${ACCOUNT_FILE}" "${SECRETS_DIRECTORY}/teanode-release.jks" \
    "${SECRETS_DIRECTORY}/store-password.txt" "${SECRETS_DIRECTORY}/google-services.json"; do
    if [[ ! -s "${REQUIRED_FILE}" ]]; then
        echo "distribute: ${REQUIRED_FILE} is missing or empty" >&2
        exit 1
    fi
done
WORK_DIRECTORY="$(mktemp -d)"
trap 'rm -rf "${WORK_DIRECTORY}"' EXIT

# Minutes since 2026-01-01 UTC (1767225600), written as a number so the
# script does not depend on GNU date.
VERSION_CODE="$(( ( $(date -u +%s) - 1767225600 ) / 60 ))"
if [[ -n "${UNSIGNED_APK_COMMAND}" ]]; then
    UNSIGNED_APK_FILE="${WORK_DIRECTORY}/unsigned.apk"
    APK_FILE="${WORK_DIRECTORY}/teanode.apk"
    # Not quoted: the command may carry arguments of its own.
    ${UNSIGNED_APK_COMMAND} "${VERSION_CODE}" "${UNSIGNED_APK_FILE}"
    "${APKSIGNER}" sign --ks "${SECRETS_DIRECTORY}/teanode-release.jks" --ks-key-alias teanode \
        --ks-pass "file:${SECRETS_DIRECTORY}/store-password.txt" --out "${APK_FILE}" "${UNSIGNED_APK_FILE}"
    "${APKSIGNER}" verify "${APK_FILE}"
else
    # The configuration is copied in for the build and taken out again, so it is
    # never committed by accident.
    trap 'rm -rf android/app/google-services.json "${WORK_DIRECTORY}"' EXIT
    cp "${SECRETS_DIRECTORY}/google-services.json" android/app/google-services.json
    (cd android && TEANODE_ANDROID_SIGNING_DIRECTORY="${SECRETS_DIRECTORY}" \
        ./gradlew --no-daemon -q :app:assembleRelease -PteanodeVersionCode="${VERSION_CODE}")
    APK_FILE=android/app/build/outputs/apk/release/app-release.apk
fi
APP_ID="$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["client"][0]["client_info"]["mobilesdk_app_id"])' \
    "${SECRETS_DIRECTORY}/google-services.json")"
VERSION_NAME="$(sed -n 's/.*versionName = "\(.*\)".*/\1/p' android/app/build.gradle.kts | head -1)"

echo "distribute: built ${VERSION_NAME} (${VERSION_CODE}) at commit $(git rev-parse --short HEAD)"
if [[ "${IS_DRY_RUN}" == true ]]; then
    if [[ -n "${KEEP_APK:-}" ]]; then cp "${APK_FILE}" "${KEEP_APK}"; fi
    echo "distribute: dry run, nothing was uploaded"
    exit 0
fi
UPLOAD_LOG="${WORK_DIRECTORY}/upload.log"
GOOGLE_APPLICATION_CREDENTIALS="${ACCOUNT_FILE}" "${FIREBASE_BINARY}" appdistribution:distribute "${APK_FILE}" \
    --app "${APP_ID}" --groups "${TESTER_GROUP}" --release-notes "${RELEASE_NOTES}" | tee "${UPLOAD_LOG}"
# The CLI names the release's own page: "Share this release with testers who have access: <url>".
INSTALL_URL="$(sed -n 's/.*Share this release with testers who have access: \(https:[^[:space:]]*\).*/\1/p' "${UPLOAD_LOG}" | tail -1)"
INSTALL_URL="${INSTALL_URL%%\?*}"
if [[ "${INSTALL_URL}" != https://appdistribution.firebase.google.com/* ]]; then
    echo "distribute: uploaded, but the CLI did not name the release page, so the update feed was not published" >&2
    exit 1
fi

# Only reached when the upload succeeded (set -e stops the script otherwise).
python3 - "${VERSION_NAME}" "${VERSION_CODE}" "${INSTALL_URL}" "${WORK_DIRECTORY}/android.json" <<'PYTHON'
import json
import sys

version, build, install_url, target = sys.argv[1:]
with open(target, "w") as feed:
    json.dump({"version": version, "build": int(build), "installUrl": install_url}, feed)
    feed.write("\n")
PYTHON
if ! gh release view "${UPDATE_CHANNEL_RELEASE}" > /dev/null 2>&1; then
    gh release create "${UPDATE_CHANNEL_RELEASE}" --prerelease --title "Android update channel" \
        --notes "The newest Android build for testers. Kept up to date by android/scripts/distribute.sh."
fi
gh release upload "${UPDATE_CHANNEL_RELEASE}" "${WORK_DIRECTORY}/android.json" --clobber
echo "distribute: sent build ${VERSION_CODE} to ${TESTER_GROUP} and published the update feed"
