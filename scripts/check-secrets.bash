#!/usr/bin/env bash
#
# Fail if anything that must never be published appears in a tracked file.
#
# The published history is a single fresh commit, so this guard is what keeps
# it clean afterwards. It scans tracked files only: whatever is gitignored is
# the operator's own runtime state and is not our business.
#
# There are two halves. The first looks for things that are secrets whatever
# they are called — keys, access ids, credentials. The second looks at every
# hostname in the tree and fails on any that is not on the allow list below,
# which is the half that catches an operator's own domain wandering into a
# comment or a test fixture. A deny list only catches the names somebody
# thought to add; an allow list catches the ones nobody thought about, which
# are the ones that leak.
#
# Run it directly, via `make check-secrets`, or from CI.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# Paths that are allowed to mention the patterns below, because they are about
# them rather than containing them.
readonly EXCLUDES=(
  ':!vendor'
  ':!web/node_modules'
  ':!web/package-lock.json'
  ':!scripts/check-secrets.bash'
)

failed=0

# report <label> <pattern> [extra git-grep flags...]
report() {
  local label="$1" pattern="$2"
  shift 2

  local matches
  if matches="$(git grep -nIE "${pattern}" -- . "${EXCLUDES[@]}" "$@" 2>/dev/null)"; then
    echo "FAIL: ${label}" >&2
    echo "${matches}" | sed 's/^/  /' >&2
    echo >&2
    failed=1
  fi
}

# --- secrets, whatever they are called ---------------------------------------

# An AWS access key id. The literal prefix is split so this line does not
# match itself.
report "AWS access key id" "\b(AK""IA|AS""IA|AG""PA|AI""DA|AR""OA|AN""PA|ANV""A|AS""CA)[0-9A-Z]{16}\b"

# An AWS shared credentials file, wherever it is named.
report "AWS credentials" "aws_(secret_access|access_key)_[a-z]+[[:space:]]*="

# A Route53 hosted zone id: Z followed by 13 or more upper-case alphanumerics.
report "Route53 hosted zone id" "\bZ[0-9A-Z]{13,}\b"

# Any private key, whatever the algorithm.
report "private key" "BEGIN [A-Z ]*PRIVATE KEY"

# Somebody's home directory. A path like this says who wrote the line and how
# their machine is laid out, and it is never what a reader should copy.
report "machine path" "/(home|Users)/[a-zA-Z][a-zA-Z0-9_.-]*/"

# A personal address at a consumer mail provider. The providers themselves are
# allowed as hostnames below, because the SMTP defaults name them.
report "personal email address" "[a-zA-Z0-9._%+-]+@(gmail|googlemail|outlook|hotmail|yahoo|icloud|protonmail)\.[a-z]+"

# --- every hostname, checked against what is allowed -------------------------

# Hostnames the tree is allowed to contain. Anything else fails, including a
# domain nobody has thought of yet, which is the point.
#
# A leading dot means "this name and anything under it". Everything else is an
# exact match. Add to this list only after asking whether the name belongs in
# a published repository at all — the answer for an operator's own domain is
# no, and the reserved names below are what a comment or a fixture should use.
readonly ALLOWED_HOSTS=(
  # Reserved for documentation and testing: RFC 2606 and RFC 6761. These are
  # what every example, comment and fixture should use.
  .example.com
  .example.net
  .example.org
  .example.edu

  # The reverse of example.com, which is how an app's own identifier and
  # return address (RFC 8252's private-use scheme) are written in examples
  # and tests: com.example.app:/oauth.
  .com.example.app

  # The project's own site, which the README and the documents link to. It is
  # published on purpose, which is the opposite of a private reference.
  .teanode.com

  # Where a provider that signs in rather than holding a key sends its
  # requests, and where it signs in. These are addresses of a public service,
  # written in the code that talks to it, in the same way the other providers
  # name theirs: nothing about them belongs to any one person, and a comment
  # naming an example instead would leave the code unable to say where it
  # actually goes.
  chatgpt.com
  auth.openai.com

  # The privacy policies of the AI companies a server may send a person's data
  # to, which the screen that asks for their agreement links to. They are
  # public pages of public companies, written in a fixed table, and the
  # tests that read it back.
  openai.com
  www.anthropic.com
  policies.google.com

  # Where each model service hands out API keys, which the welcome page
  # links to from the key field: a public page of each service, needed by
  # somebody who has just been asked for a key they do not have yet.
  platform.openai.com
  console.anthropic.com
  aistudio.google.com

  # The weather service a journal day's weather comes from: a public service
  # with a history of every day, which the code that asks it and the journal's
  # plan have to name.
  .open-meteo.com

  # Where the table of cities that names a photo's place comes from: a public
  # data service, which its license asks to be credited, and which the script
  # that rebuilds the table downloads from.
  .geonames.org

  # Apple's public services, which the iPhone app's plan and README name:
  # the developer site, App Store Connect, and the push service the relay
  # sends to.
  .apple.com

  # Google's public services, which the Android app's push relay and update
  # channel name: the Firebase Cloud Messaging API and the OAuth endpoint its
  # service account trades with, the type URL its error answers carry, and
  # the two places an Android update is installed from (Firebase's tester
  # distribution and Google Play).
  fcm.googleapis.com
  oauth2.googleapis.com
  www.googleapis.com
  type.googleapis.com
  appdistribution.firebase.google.com
  appdistribution.firebase.dev
  play.google.com

  # The iPhone app's bundle and app group identifiers. They are written like
  # host names in reverse, from the project's own domain, and name no
  # machine. A leading dot also allows group.com.teanode.app.
  .com.teanode.app

  # The bank data provider an operator can offer, for the same reason: its API
  # and the script its linking window loads from are addresses of a public
  # service that the code and the finance accounts plan have to name.
  .plaid.com

  # Where the exchange rates for converting between currencies come from: the
  # European Central Bank's public reference rates, which the code fetches and
  # the finance accounts plan names.
  www.ecb.europa.eu

  # Where places are named and drawn from, by default: the OpenStreetMap
  # Foundation's usage policy for its public naming server, which the code
  # that asks it cites, and the free public server of map tiles and styles
  # the configuration defaults to. Both are addresses of public services that
  # the code and the location plan have to name.
  operations.osmfoundation.org
  .openfreemap.org

  # The services the published skills call. They are in the fixtures under
  # internal/skills/testdata, which are the registry's own files kept
  # verbatim so that a change to what it publishes shows up as a test
  # failure. Rewriting them to example.com would defeat that.
  .openstreetmap.org
  .weather.gov
  .dictionaryapi.dev
  .newsapi.org

  # The service the published source types link to, in the same way: the
  # fixtures under internal/sources/testdata are the source types
  # registry's files kept verbatim. The Gmail type links each thread to
  # where Gmail shows it.
  mail.google.com

  # Where Chrome sends an extension's sign-in back to: a fixed name of the
  # browser's, under which every extension has an address.
  .chromiumapp.org

  # The chat apps a person's own bot talks to, at their published API
  # addresses, and the names Discord's gateways answer on.
  .telegram.org
  .discord.com
  .discord.gg
  .discordapp.com

  # The model services and the search service the agent can be pointed at,
  # as the defaults a provider of that kind is given when no base URL is
  # set. Public API endpoints, named in their own documentation.
  api.openai.com
  # Official transcription capability, pricing and deprecation sources cited
  # by the recording implementation plan, not operator-specific hostnames.
  developers.openai.com
  api.anthropic.com
  generativelanguage.googleapis.com
  api.search.brave.com

  # Papers and articles the memory plans cite: published work of others
  # that a reader is meant to follow.
  .arxiv.org
  .letta.com
  .mastra.ai
  hindsight.vectorize.io

  # Where the project lives, and what it is written in. The raw host is where
  # the deployment guide fetches the compose file from.
  .github.com
  raw.githubusercontent.com
  .golang.org
  .go.dev
  .gopkg.in
  # The module path of the YAML library, which go.sum names.
  go.yaml.in
  .gorm.io
  # The module path of the QR code encoder, which go.mod and go.sum name.
  rsc.io
  # A module host, appearing only in go.mod and go.sum as the name of a
  # dependency. Vanity import paths are hostnames whether or not anything is
  # served there.
  .go.uber.org

  # Standards and references quoted in comments and documentation.
  .ietf.org
  .rfc-editor.org
  .wikipedia.org
  .openspf.org
  .spamhaus.org
  # The default block lists and rule update channel the built-in spam filter
  # ships with. They are public services this server queries by name, so the
  # names are configuration rather than a private reference.
  .spamcop.net
  .spamassassin.org
  # Named in NOTICE as the source of the optional rule data, which the
  # licence requires attributing.
  .apache.org
  .semver.org
  .keepachangelog.com
  .unicode.org
  .w3.org
  # The XML namespace of the CalDAV and CardDAV change tag (getctag), which a
  # PROPFIND answer must name word for word. A namespace, not a host anything
  # connects to.
  .calendarserver.org

  # A program inside the ClamAV image, named by the compose health check. It
  # ends in a real TLD but is a file on a container, not a host.
  clamdcheck.sh

  # Services the code actually talks to.
  .letsencrypt.org
  .ipify.org
  icanhazip.com

  # Container registries named in the release workflow.
  .ghcr.io
  .gcr.io
  .docker.com
  .docker.io

  # The SMTP endpoints of the providers the outgoing relay has presets for.
  # Public, documented, and the whole point of the presets: an operator picks
  # one and the host is filled in. Nothing here identifies a deployment.
  smtp.gmail.com
  .amazonaws.com
  smtp.postmarkapp.com
  smtp.resend.com

  # Named by the SMTP defaults as senders worth trusting, and in the comments
  # explaining why. These are hostnames here, not anybody's address — an
  # address at one of them is caught by the rule above.
  google.com
  support.google.com

  # Google's public mail exchanger, named in the getting-started guide as the
  # host to open a connection to when checking whether outbound port 25 is
  # blocked. Anybody can connect to it; that is the point of the check.
  gmail-smtp-in.l.google.com
  outlook.com
  yahoo.com

  # Not a host anybody visits: the SPF macro test checks that "+a:o7-%{o7}-o7"
  # expands with the sender domain in the middle, so the name the resolver is
  # asked for is literally this. It has to match what expansion produces.
  o7-example.com

  # RFC 3464 appendix D, quoted verbatim in the delivery-report fixtures so
  # that what is parsed in the tests is what the specification describes.
  cs.utk.edu
  larry.slip.umd.edu
  sdcc13.ucsd.edu
  sun2.nsfnet-relay.ac.uk
  .vnet.ibm.com
  hpnjld.njd.hp.com
  hpnjld.njd.jp.com
  de-montfort.ac.uk

  # Not hostnames: Swift in the iPhone app that reads as one. A mail's carbon
  # copy (`draft.cc`), the app model (`self.app`), a notification's payload
  # (`pressed.info`) and SF Symbols' names (`selection.pin.in`,
  # `arrow.up.forward.app`). Listed
  # exactly rather than dropping `.cc`, `.app`, `.info` or `.in` from the TLDs
  # below, which would hide real names under them.
  draft.cc
  reply.cc
  message.cc
  model.cc
  all.cc
  self.app
  delegate.app
  pressed.info
  selection.pin.in
  arrow.up.forward.app

  # Not hostnames: Kotlin in the Android app that reads as one. The Java and
  # Android packages it imports (`java.io`, `android.net`), and kotlinx's
  # `.int` accessor on a JSON value. Listed exactly, as the Swift ones above.
  java.io
  java.net
  javax.net
  android.net
  android.app
  androidx.core.app
  androidx.test.core.app
  androidx.appcompat.app
  kotlinx.serialization.json.int
  primitive.int
  org.junit.jupiter.api.io
  # An invented app package in the passkey tests, written like a host name in
  # reverse.
  org.example.app

  # The Android app's public neighbours: the XML namespace of every Android
  # resource, where the Gradle wrapper downloads Gradle, the maps links a chat
  # opens in the maps app, and the package names of browsers autofill trusts,
  # which are written like host names in reverse.
  schemas.android.com
  services.gradle.org
  maps.google.com
  com.chrome.dev
  com.sec.android.app
  # Browsers in the published list of apps allowed to ask for a passkey on a
  # website's behalf (android/app/src/main/assets), also package names.
  com.microsoft.emmx.dev
  io.island.island.dev
)

# Top-level domains worth looking for. Restricted rather than open-ended so a
# Go selector like `strings.Contains` is not mistaken for a hostname, and
# matched in lower case only for the same reason: a real TLD is never
# capitalised, and an exported Go method almost always is.
# `.email` and `.store` are real top-level domains and are deliberately absent:
# `alias.email` and `self.store` are field accesses, they occur far more often
# than either TLD, and nobody here owns one.
readonly TLDS='com|net|org|edu|gov|mil|int|io|dev|app|sh|fm|so|me|tv|cc|co|info|biz|xyz|cloud|life|love|site|online|tech|blog|news|wiki|uk|us|ca|de|fr|jp|cn|au|nl|se|ch|it|es|ru|br|in|kr|nz|pl|tr'

# Names reserved by RFC 6761 for testing. A hostname under any of them is
# always fine, whatever is in front of it.
readonly RESERVED_TLDS='test|invalid|localhost|example'

# Filenames in this repository, so that `release.sh` is read as the script it
# is rather than as a domain under a TLD somebody really does sell. Asking the
# repository rather than keeping a list of extensions matters: `.sh` and `.dev`
# are both real TLDs, and excluding them wholesale would blind this check to a
# domain that happens to end in one.
# Each filename is recorded along with every prefix of it that ends at a dot,
# so that `docker-compose.dev` is recognised from `docker-compose.dev.yml`.
declare -A REPOSITORY_FILES=()
while IFS= read -r path; do
  name="${path##*/}"
  while [[ "${name}" == *.* ]]; do
    REPOSITORY_FILES["${name}"]=1
    name="${name%.*}"
  done
done < <(git ls-files)

is_repository_file() {
  [[ -n "${REPOSITORY_FILES[$1]:-}" ]]
}

host_allowed() {
  local host="$1" allowed
  for allowed in "${ALLOWED_HOSTS[@]}"; do
    if [[ "${allowed}" == .* ]]; then
      # A leading dot allows the name itself and anything under it.
      [[ "${host}" == "${allowed#.}" || "${host}" == *"${allowed}" ]] && return 0
    else
      [[ "${host}" == "${allowed}" ]] && return 0
    fi
  done
  return 1
}

# Every hostname in the tree, with where it was found.
found="$(git grep -nIoE "\b([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+(${TLDS}|${RESERVED_TLDS})\b" \
  -- . "${EXCLUDES[@]}" 2>/dev/null || true)"

unexpected=""
while IFS= read -r line; do
  [[ -z "${line}" ]] && continue

  # git grep -o prints path:line:match.
  host="${line##*:}"

  # A name under a reserved TLD is always allowed.
  [[ "${host}" =~ \.(${RESERVED_TLDS})$ ]] && continue

  # A filename is not a hostname.
  is_repository_file "${host}" && continue

  host_allowed "${host}" && continue

  unexpected+="${line}"$'\n'
done <<<"${found}"

if [[ -n "${unexpected}" ]]; then
  echo "FAIL: hostname that is not on the allow list" >&2
  echo "${unexpected}" | sed '/^$/d; s/^/  /' >&2
  echo >&2
  failed=1
fi

if [[ "${failed}" -ne 0 ]]; then
  cat >&2 <<'EOF'
One or more secrets or private references were found in tracked files.

For a secret, remove it. For a hostname, rewrite it to one of the reserved
documentation names — example.com, example.net, or anything under .test,
.example, .invalid or .localhost — which is what comments, fixtures and
documentation should use.

If a hostname genuinely belongs in a published repository, add it to
ALLOWED_HOSTS in scripts/check-secrets.bash with a comment saying why. A
leading dot allows a name and everything under it.
EOF
  exit 1
fi

echo "no secrets found in tracked files"
