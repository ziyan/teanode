package upgrade

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// Repository is where releases are looked for, as "owner/name".
//
// Compiled in rather than configured. A mail server that can be pointed at
// somebody else's builds is a mail server whose dashboard session is worth
// stealing for that alone; this way the worst a stolen session can do is
// install a release of this program.
const Repository = "ziyan/teanode"

// releaseEndpoint lists GitHub's newest releases. Public releases need no credential, and
// none is ever sent: this request says which program is asking and nothing
// about the deployment asking it.
const releaseEndpoint = "https://api.github.com/repos/%s/releases?per_page=100"

// checksumsAsset is the file every release carries listing the SHA-256 of the
// binaries beside it.
const checksumsAsset = "SHA256SUMS"

// release is the part of GitHub's answer this needs.
type release struct {
	Tag   string `json:"tag_name"`
	Name  string `json:"name"`
	Notes string `json:"body"`
	URL   string `json:"html_url"`
	Draft bool   `json:"draft"`
	// IsPrerelease is one for trying out, which nobody is moved to.
	IsPrerelease bool `json:"prerelease"`
	Assets       []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// assetName is what the binary for this machine is called in a release, and
// matches the names .github/scripts/release.sh writes.
func assetName() string {
	return fmt.Sprintf("%s-%s-%s", serverBinary, runtime.GOOS, runtime.GOARCH)
}

// assetUrl finds one asset by name.
func (self *release) assetUrl(name string) string {
	for _, asset := range self.Assets {
		if asset.Name == name {
			return asset.URL
		}
	}
	return ""
}

// version is the release's version without the leading "v".
func (self *release) version() string {
	return strings.TrimPrefix(strings.TrimSpace(self.Tag), "v")
}

// latestSignedRelease asks what the newest signed release is. A release is
// published by itself and signed later, so the newest of all may not be yet.
//
// The timeout is short and the body is capped: this runs on a schedule on a
// machine whose job is mail, and an endpoint that hangs must not become a
// goroutine that stays.
func latestSignedRelease(ctx context.Context, client *http.Client, endpoint string) (*release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "teanode")

	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("upgrade: cannot reach the release list: %w", err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upgrade: the release list answered %s", response.Status)
	}

	// A release's description and files are a few kilobytes each; anything of
	// this size is not an answer to this question.
	body, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("upgrade: cannot read the release list: %w", err)
	}

	var releases []*release
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, fmt.Errorf("upgrade: cannot read the release list: %w", err)
	}
	var newest *release
	for _, found := range releases {
		if found.Draft || found.IsPrerelease || found.assetUrl(signatureAsset) == "" {
			continue
		}
		if _, err := parseVersion(found.version()); err != nil {
			continue
		}
		if newest == nil || isUpgrade(newest.version(), found.version()) {
			newest = found
		}
	}
	if newest == nil {
		return nil, fmt.Errorf("upgrade: none of the newest %d releases is signed", len(releases))
	}
	return newest, nil
}
