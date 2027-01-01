package mail

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The image proxy fetches only what the message itself links to. This is the
// list it checks against: the sources the sanitizer held back, exactly as the
// dashboard sends them back (decoded, and not trimmed or rewritten).
func TestRemoteImageAddressesAreThoseTheMessageLinksTo(t *testing.T) {
	t.Parallel()

	headers := []string{"Content-Type: text/html; charset=utf-8\r\n"}
	body := []byte(`<p>hello</p>` +
		`<img src="https://images.example.test/a.gif?x=1&amp;y=2">` +
		`<img src="  http://images.example.test/b.png ">` +
		`<img src="cid:inline-one">` +
		`<img src="data:image/gif;base64,R0lGODlhAQABAAAAACw=">`)

	got, err := RemoteImageAddresses(headers, body)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://images.example.test/a.gif?x=1&y=2", "http://images.example.test/b.png"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RemoteImageAddresses = %q, want %q", got, want)
	}
}

func TestRemoteImageAddressesOfAPlainTextMessageAreNone(t *testing.T) {
	t.Parallel()

	got, err := RemoteImageAddresses([]string{"Content-Type: text/plain\r\n"}, []byte("see https://images.example.test/a.gif\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("a plain text message names pictures: %q", got)
	}
}

func TestMalformedMailKeepsMessageTextOutOfLogsAndErrors(t *testing.T) {
	var warnings bytes.Buffer
	previous := log
	log = logging.MustGetLogger("apigraph")
	t.Cleanup(func() { log = previous })
	log.SetBackend(logging.AddModuleLevel(logging.NewLogBackend(&warnings, "", 0)))

	// The first part fails to decode. The next fails before the decoder runs.
	const privateText = "invented folded paper"
	headers := []string{"Content-Type: multipart/mixed; boundary=sample"}
	body := "--sample\r\nContent-Transfer-Encoding: base64\r\n\r\n!\r\n" +
		"--sample\r\n" + privateText + "\r\n\r\nbody\r\n--sample--\r\n"
	_, err := RenderContent("sample-mail", headers, []byte(body))
	if err == nil || errorprefix.ForPerson(err) != "cannot read the message" {
		t.Fatalf("unexpected reader error: %v", err)
	}
	if strings.Contains(warnings.String(), privateText) || strings.Contains(err.Error(), privateText) {
		t.Fatal("malformed header reached the log or the answer")
	}
	if !strings.Contains(warnings.String(), "sample-mail") || !strings.Contains(warnings.String(), "base64") || strings.Contains(warnings.String(), "illegal base64") {
		t.Fatalf("unexpected decoder warning: %s", warnings.String())
	}
}
