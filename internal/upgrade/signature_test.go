package upgrade

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/util/signingkey"
)

// releaseListServer answers with releases as given, whose files are the last
// one's: a binary, its true checksum, and the signature given.
func releaseListServer(t *testing.T, signature string, releases func(address string) []map[string]any) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	binary := []byte("the new binary")
	mux.HandleFunc("/binary", func(writer http.ResponseWriter, _ *http.Request) { _, _ = writer.Write(binary) })
	mux.HandleFunc("/sums", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(writer, "%s  %s\n", sha256Of(binary), assetName())
	})
	mux.HandleFunc("/signature", func(writer http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprintln(writer, signature) })
	mux.HandleFunc("/release", func(writer http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(writer).Encode(releases(server.URL))
	})
	return server
}

// A checksum that is right proves nothing by itself: whoever changes the binary
// in a release can change that too.
func TestAReleaseIsInstalledOnlyWithAValidSignature(t *testing.T) {
	t.Parallel()
	sums := fmt.Sprintf("%s  %s\n", sha256Of([]byte("the new binary")), assetName())
	for name, each := range map[string]struct {
		signature   string
		isInstalled bool
	}{
		"signed":                      {signatureOf("0.9.0", sums), true},
		"of other checksums":          {signatureOf("0.9.0", "other"), false},
		"of an older release's files": {signatureOf("0.8.0", sums), false},
		"not a signature":             {"<html>not found</html>", false},
		"empty":                       {"", false},
	} {
		executable := filepath.Join(t.TempDir(), "teanode")
		if err := os.WriteFile(executable, []byte("the old binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		server := releaseListServer(t, each.signature, func(address string) []map[string]any {
			return []map[string]any{releaseDocument(address, "0.9.0")}
		})
		err := testManager(t, executable, server.URL, server.Client(), "0.1.0", func() {}).Apply(context.Background(), "")
		if (err == nil) != each.isInstalled || (err != nil && !strings.Contains(err.Error(), "signature")) {
			t.Errorf("%s: %v", name, err)
		}
		content, _ := os.ReadFile(executable)
		if isReplaced := string(content) == "the new binary"; isReplaced != each.isInstalled {
			t.Errorf("%s: the binary is now %q", name, content)
		}
	}
}

func TestTheNewestSignedReleaseIsOffered(t *testing.T) {
	t.Parallel()
	server := releaseListServer(t, "", func(address string) []map[string]any {
		unsigned := releaseDocument(address, "0.12.0")
		unsigned["assets"] = unsigned["assets"].([]map[string]any)[:2]
		draft, prerelease := releaseDocument(address, "0.11.0"), releaseDocument(address, "0.10.1")
		draft["draft"], prerelease["prerelease"] = true, true
		return []map[string]any{unsigned, draft, prerelease, releaseDocument(address, "0.9.0"), releaseDocument(address, "0.10.0")}
	})
	found, err := latestSignedRelease(context.Background(), server.Client(), server.URL+"/release")
	if err != nil || found.version() != "0.10.0" {
		t.Fatalf("%+v %v", found, err)
	}

	none := releaseListServer(t, "", func(string) []map[string]any { return []map[string]any{{"tag_name": "v0.12.0"}} })
	if _, err := latestSignedRelease(context.Background(), none.Client(), none.URL+"/release"); err == nil {
		t.Fatal("a release nobody signed was offered")
	}
}

func TestTheBuiltInReleaseKeyIsAKey(t *testing.T) {
	t.Parallel()
	if _, err := signingkey.Parse(releaseKeyPEM); err != nil {
		t.Fatal(err)
	}
}
