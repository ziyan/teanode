package apimail

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/bimi"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/util/safefetch"
)

// The remote image proxy.
//
// A message from a stranger links to images on the sender's server. Letting
// the browser fetch them directly hands that server the reader's address, the
// reader's user agent, and the fact that this particular message was opened at
// this particular moment — which is what a tracking pixel is for. Fetching
// them here instead means the sender learns that the mail server looked, which
// it could have worked out anyway, and nothing about who was reading.
//
// It also means the dashboard's content security policy can say img-src 'self'
// and mean it: with no proxy, allowing remote images means allowing the page
// to load an image from anywhere, and a policy with https: in it is not a
// policy.
//
// Only after the reader asks. Nothing here fires on its own — the blocked
// images stay blocked until somebody presses the button, which is the same
// decision as before; this only changes who does the fetching.

// remoteMaximumSize is enough for any image a message legitimately embeds,
// and small enough that a hostile server cannot use this to fill a disk or
// a pipe. The time a fetch may take is safefetch's.
const remoteMaximumSize = 8 << 20

// remoteView fetches one image a message linked to, for a reader who asked.
//
// SSRF is the whole risk here: the address comes out of mail written by a
// stranger, and this server sits inside a network that stranger cannot reach.
// The guards, in the order they apply:
//
//	the scheme must be http or https  — no file:, no gopher:, no data:
//	every resolved address is checked  — not just the first, and the check is
//	                                     on the addresses actually dialled
//	                                     rather than on the hostname, so a
//	                                     name resolving to 127.0.0.1 fails
//	redirects are followed but re-checked — a public host redirecting to
//	                                     169.254.169.254 is the classic way in
//	only images come back              — the reply is served as an image or
//	                                     not at all, so this cannot be used to
//	                                     read an internal page's HTML
//	the reply is capped and the request has no credentials of any kind
func (self *mail) remoteView(response http.ResponseWriter, request *http.Request) {
	if err := self.requireOperator(request); err != nil {
		http.Error(response, "not logged in", http.StatusUnauthorized)
		return
	}

	// The message has to exist and be one this operator can see. Not because
	// the fetch needs it, but because an endpoint that fetches any address
	// for anybody with a session is a worse thing to have than one that does
	// it only from a message they were already reading.
	variables := mux.Vars(request)
	headers, body, err := self.load(request, variables["mailId"])
	if err != nil {
		self.fail(response, variables["mailId"], err)
		return
	}

	target, err := safefetch.ParseTarget(request.URL.Query().Get("url"))
	if err != nil {
		http.Error(response, "not a fetchable address", http.StatusBadRequest)
		return
	}

	// And the address has to be one that message links to. A message id is
	// not a secret (a reply that quotes a picture carries it), so without
	// this a stranger could name a message the reader can open and an
	// address of their own in a message they sent, and be told when it was
	// opened.
	linked, err := apigraph.RemoteImageAddresses(headers, body)
	if err != nil {
		log.Warningf("failed to read the pictures of mail %q: %s", variables["mailId"], err)
		http.Error(response, "could not read the message", http.StatusInternalServerError)
		return
	}
	if !slices.Contains(linked, request.URL.Query().Get("url")) {
		http.Error(response, "that message does not link to it", http.StatusNotFound)
		return
	}

	contentType, body, err := safefetch.Image(request.Context(), target, remoteMaximumSize, func(contentType string) bool {
		return remoteImageTypes[contentType]
	})
	switch {
	case errors.Is(err, safefetch.ErrNotImage):
		// Served as an image or not at all. Without this the proxy would
		// happily relay an internal service's JSON to whoever wrote the
		// message — which is the same hole SSRF opens, one step later.
		http.Error(response, "not an image", http.StatusUnsupportedMediaType)
		return
	case err != nil:
		log.Debugf("failed to fetch remote image %q: %s", target.Redacted(), err)
		http.Error(response, "could not fetch it", http.StatusBadGateway)
		return
	}

	response.Header().Set("Content-Type", contentType)
	response.Header().Set("X-Content-Type-Options", "nosniff")
	// Not cached by anything shared: which images were fetched is a record of
	// which message somebody opened.
	response.Header().Set("Cache-Control", "private, max-age=300")
	response.WriteHeader(http.StatusOK)
	if _, err := response.Write(body); err != nil {
		log.Debugf("failed to write remote image %q: %s", target.Redacted(), err)
	}
}

// senderLogoView serves the logo a sending domain publishes, as this server
// fetched and cached it.
//
// From the cache and never from the sender: a request to the sender's server
// at the moment a message is opened tells them which address is reading what
// and when, which is the whole reason the image proxy above exists. What is
// cached was fetched by the background job, on nobody's schedule but this
// server's.
//
// Served as an image and with a policy that allows it nothing. An SVG can
// carry script, and the only thing standing between a stranger's file and the
// dashboard's origin is that the browser is told to treat it as an image and
// to run nothing in it.
func (self *mail) senderLogoView(response http.ResponseWriter, request *http.Request) {
	if err := self.requireOperator(request); err != nil {
		http.Error(response, "not logged in", http.StatusUnauthorized)
		return
	}
	domain := strings.ToLower(strings.TrimSpace(mux.Vars(request)["domain"]))
	if domain == "" {
		http.Error(response, "no domain", http.StatusBadRequest)
		return
	}

	var logo *db.BimiLogo
	if err := self.database.TransactionContext(request.Context(), func(tx db.Transaction) error {
		found, err := tx.GetBimiLogo(domain, bimi.DefaultSelector)
		logo = found
		return err
	}); err != nil {
		log.Errorf("failed to read the logo of %q: %s", domain, err)
		http.Error(response, "cannot read", http.StatusInternalServerError)
		return
	}
	if logo == nil || len(logo.Content) == 0 {
		http.Error(response, "no logo", http.StatusNotFound)
		return
	}

	response.Header().Set("Content-Type", logo.ContentType)
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	// A mark changes rarely and this server has already decided how often to
	// ask the domain about it.
	response.Header().Set("Cache-Control", "private, max-age=3600")
	if _, err := response.Write(logo.Content); err != nil {
		log.Debugf("failed to write the logo of %q: %s", domain, err)
	}
}

// remoteImageTypes are the pictures a message's linked image may be.
var remoteImageTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true,
	"image/webp": true, "image/bmp": true, "image/x-icon": true,
}
