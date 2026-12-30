package browser

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/safefetch"
)

//go:embed snapshot.js
var snapshotScript string

// Browser is a connection to a Chrome.
type Browser struct {
	connection *connection

	// Guard says whether an address may be reached; nil uses the fetch
	// guard alone.
	guard func(host string) error

	// The only way out of a page: Chrome is given this proxy for every
	// context, so nothing resolves a name for it but us.
	proxy *guardedProxy

	mutex    sync.Mutex
	contexts map[string]*Context
}

// Settings are what a browser needs.
type Settings struct {
	// Endpoint is http://host:9222 or a ws:// debugger address.
	Endpoint string

	// AllowPrivate lists hosts or CIDRs the operator lets the browser
	// reach although they are private.
	AllowPrivate []string

	// ProxyListen is where the guarded proxy binds. Empty means every
	// address on an unused port, and Chrome is told the address its own
	// connection to this server came from -- which is reachable from
	// wherever it is running.
	ProxyListen string
}

// Connect reaches a browser at its endpoint.
func Connect(ctx context.Context, settings *Settings) (*Browser, error) {
	address, err := endpointAddress(ctx, settings.Endpoint)
	if err != nil {
		return nil, err
	}
	connection, err := dial(ctx, address)
	if err != nil {
		return nil, err
	}
	// Read through safefetch, which is where an entry's meaning is defined:
	// the same list is handed to skills, and two readings of one
	// operator-facing list is how they come to mean different things.
	allowance := safefetch.ParseAllowance(settings.AllowPrivate)
	allowed := allowance.Networks()
	allowedHosts := allowance.Hosts()
	// The proxy first: a browser whose requests cannot be guarded is worse
	// than no browser, so failing to start it fails the connection.
	announce := proxyAnnounceHost(connection.socket.LocalAddr(), "127.0.0.1")
	proxy, err := newGuardedProxy(proxyListenAddress(settings.ProxyListen, announce), announce, allowedHosts, allowed)
	if err != nil {
		_ = connection.close()
		return nil, err
	}
	self := &Browser{connection: connection, proxy: proxy, contexts: map[string]*Context{}}
	self.guard = func(host string) error {
		if allowedHosts[strings.TrimSpace(strings.ToLower(host))] {
			return nil
		}
		return guardHost(host, allowed)
	}
	return self, nil
}

// guardHost resolves a host and refuses what the fetch guard refuses,
// unless the operator allowed it.
func guardHost(host string, allowed []*net.IPNet) error {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return fmt.Errorf("browser: no host")
	}
	addresses, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("browser: cannot resolve %s: %w", host, err)
	}
	for _, ip := range addresses {
		permitted := false
		for _, network := range allowed {
			if network.Contains(ip) {
				permitted = true
				break
			}
		}
		if permitted {
			continue
		}
		if err := safefetch.AllowAddress(net.JoinHostPort(ip.String(), "0")); err != nil {
			return fmt.Errorf("browser: %s is not a public address", host)
		}
	}
	return nil
}

// Close ends every context and the connection.
func (self *Browser) Close() error {
	for _, context := range self.listContexts() {
		_ = context.Close()
	}
	if self.proxy != nil {
		self.proxy.Close()
	}
	return self.connection.close()
}

func (self *Browser) listContexts() []*Context {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	contexts := make([]*Context, 0, len(self.contexts))
	for _, context := range self.contexts {
		contexts = append(contexts, context)
	}
	return contexts
}

// Context is a fresh, isolated browser context with one page in it: no
// cookies, no storage, no history from anyone else.
type Context struct {
	browser *Browser

	mutex  sync.Mutex
	closed bool
	lastAt time.Time

	// contextId, targetId and sessionId are the browser context, the page and
	// the session this value drives. Reset replaces them, so they are read
	// with the mutex held (see session), and pageDone is closed when they are
	// replaced or the context closes, to end what was started for them.
	contextId string
	targetId  string
	sessionId string
	pageDone  chan struct{}

	// filled is what a sign-in put into the page, kept for the life of the
	// page (see FilledValues). filledWatch is closed when the context closes,
	// to end the watch for the page's own navigations, which is started the
	// first time something is filled.
	filled      FilledValues
	filledWatch chan struct{}
	isWatching  bool
	// commitCount numbers the main frame's commits since the watch began,
	// and currentEntryId and knownEntryIds are the navigation history's
	// entries, by which a new page is told from a move back or forward.
	commitCount    int64
	currentEntryId int
	knownEntryIds  map[int]bool
	// historyWait, when set, replaces historyAfterCommitWait. Tests only.
	historyWait            time.Duration
	beforeEvaluateForTests func()
	watchProcessedForTests chan watchedEvent
	watchDoneForTests      chan struct{}

	// heldPasskey is the virtual authenticator a passkey sign-in put in the
	// page; nil when there is none.
	heldPasskey *heldPasskey
}

type watchedEvent struct {
	method  string
	address string
}

// openedPage is a browser context with one page in it, attached to.
type openedPage struct {
	contextId string
	targetId  string
	sessionId string
}

// NewContext opens a context and a blank page in it.
func (self *Browser) NewContext(ctx context.Context) (*Context, error) {
	opened, err := self.openPage(ctx)
	if err != nil {
		return nil, err
	}
	page := &Context{browser: self, contextId: opened.contextId, targetId: opened.targetId, sessionId: opened.sessionId, lastAt: time.Now(), filledWatch: make(chan struct{}), pageDone: make(chan struct{})}
	go page.guardRequests(opened.sessionId, page.pageDone)
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.contexts[opened.contextId] = page
	return page, nil
}

// openPage makes a browser context and a blank page in it, with every request
// of the page guarded. The caller starts answering the paused requests
// (guardRequests) and owns the context from then on.
func (self *Browser) openPage(ctx context.Context) (*openedPage, error) {
	var created struct {
		BrowserContextID string `json:"browserContextId"`
	}
	// Every request this context makes goes through the guarded proxy, which
	// is where the name is resolved and where the address is checked.
	//
	// "<-loopback>" is the whole of the second line, and leaving it out made
	// the first line a decoration: Chrome bypasses a proxy for localhost and
	// for link-local names by default, which is precisely the set a page must
	// not be able to reach. Measured against a real Chrome -- with the list
	// unset the page read a server on 127.0.0.1 straight through.
	if err := self.connection.call(ctx, "", "Target.createBrowserContext", map[string]any{
		"disposeOnDetach": true,
		"proxyServer":     self.proxy.URL(),
		"proxyBypassList": "<-loopback>",
	}, &created); err != nil {
		return nil, err
	}
	var target struct {
		TargetID string `json:"targetId"`
	}
	if err := self.connection.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank", "browserContextId": created.BrowserContextID}, &target); err != nil {
		return nil, err
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := self.connection.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		return nil, err
	}
	// The page never downloads, and every request it makes is checked.
	_ = self.connection.call(ctx, attached.SessionID, "Page.enable", nil, nil)
	_ = self.connection.call(ctx, attached.SessionID, "Runtime.enable", nil, nil)
	_ = self.connection.call(ctx, attached.SessionID, "Browser.setDownloadBehavior", map[string]any{"behavior": "deny", "browserContextId": created.BrowserContextID}, nil)
	// Without the guard nothing is checked, so a page that cannot be
	// guarded is a page that is not opened.
	if err := self.connection.call(ctx, attached.SessionID, "Fetch.enable", map[string]any{
		"patterns":           []map[string]any{{"urlPattern": "*", "requestStage": "Request"}},
		"handleAuthRequests": true,
	}, nil); err != nil {
		_ = self.connection.call(ctx, "", "Target.disposeBrowserContext", map[string]any{"browserContextId": created.BrowserContextID}, nil)
		return nil, fmt.Errorf("browser: cannot guard the page's requests: %w", err)
	}
	return &openedPage{contextId: created.BrowserContextID, targetId: target.TargetID, sessionId: attached.SessionID}, nil
}

// session is the session of the page this value drives now.
func (self *Context) session() string {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.sessionId
}

// Reset throws the page away and opens a new one in a new browser context, as
// when it was first opened: no cookie, storage, history, window or worker from
// before is there. A script the agent ran leaves things behind that outlive
// its page, so a site it ran a script on is not filled again until this is
// done (see CheckNotScripted); the values to hide from the model stay hidden.
func (self *Context) Reset(ctx context.Context) error {
	if self.isClosed() {
		return fmt.Errorf("browser: the page is closed")
	}
	// The new page first, so that a failure leaves the old one as it was.
	opened, err := self.browser.openPage(ctx)
	if err != nil {
		return err
	}
	old, fresh, isReplaced := self.replacePage(opened)
	if !isReplaced {
		_ = self.browser.connection.call(ctx, "", "Target.disposeBrowserContext", map[string]any{"browserContextId": opened.contextId}, nil)
		return fmt.Errorf("browser: the page is closed")
	}
	self.browser.moveContext(old.contextId, opened.contextId, self)
	go self.guardRequests(opened.sessionId, fresh)
	// What the old page started ends with it.
	if old.heldPasskey != nil {
		close(old.heldPasskey.done)
	}
	close(old.filledWatch)
	close(old.pageDone)
	self.filled.ForgetPages()
	disposeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return self.browser.connection.call(disposeCtx, "", "Target.disposeBrowserContext", map[string]any{"browserContextId": old.contextId}, nil)
}

func (self *Context) isClosed() bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.closed
}

// pageParts is what has to be ended when a page is replaced or closed.
type pageParts struct {
	contextId   string
	filledWatch chan struct{}
	pageDone    chan struct{}
	heldPasskey *heldPasskey
}

// replacePage makes opened the page this value drives, unless it is closed. It
// gives what the old page had, and the new page's done channel.
func (self *Context) replacePage(opened *openedPage) (pageParts, chan struct{}, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.closed {
		return pageParts{}, nil, false
	}
	old := pageParts{contextId: self.contextId, filledWatch: self.filledWatch, pageDone: self.pageDone, heldPasskey: self.heldPasskey}
	self.contextId, self.targetId, self.sessionId = opened.contextId, opened.targetId, opened.sessionId
	self.pageDone = make(chan struct{})
	self.filledWatch = make(chan struct{})
	self.isWatching = false
	self.commitCount = 0
	self.currentEntryId = 0
	self.knownEntryIds = nil
	self.heldPasskey = nil
	self.lastAt = time.Now()
	return old, self.pageDone, true
}

func (self *Browser) moveContext(oldContextId, contextId string, page *Context) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	delete(self.contexts, oldContextId)
	self.contexts[contextId] = page
}

func (self *Browser) forgetContext(contextId string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	delete(self.contexts, contextId)
}

// guardRequests answers every paused request of one session: continued when
// its host is allowed, failed otherwise. It ends when done is closed.
func (self *Context) guardRequests(sessionId string, done <-chan struct{}) {
	defer deferutil.Recover()
	events, stop := self.browser.connection.listen(sessionId)
	defer stop()
	for {
		var event *message
		select {
		case <-done:
			return
		case event = <-events:
		}
		if event.Method == "Fetch.authRequired" {
			self.answerProxy(sessionId, event)
			continue
		}
		if event.Method != "Fetch.requestPaused" {
			continue
		}
		var paused struct {
			RequestID string `json:"requestId"`
			Request   struct {
				URL string `json:"url"`
			} `json:"request"`
		}
		if err := json.Unmarshal(event.Parameters, &paused); err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := self.allowed(paused.Request.URL); err != nil {
			_ = self.browser.connection.call(ctx, sessionId, "Fetch.failRequest", map[string]any{"requestId": paused.RequestID, "errorReason": "AccessDenied"}, nil)
		} else {
			_ = self.browser.connection.call(ctx, sessionId, "Fetch.continueRequest", map[string]any{"requestId": paused.RequestID}, nil)
		}
		cancel()
	}
}

// answerProxy hands Chrome the password for this server's own proxy. It is
// the only thing that ever asks the page for one: a site asking for a
// password is answered with "Default", which is a refusal to type anything.
func (self *Context) answerProxy(sessionId string, event *message) {
	var asked struct {
		RequestID     string `json:"requestId"`
		AuthChallenge struct {
			Source string `json:"source"`
		} `json:"authChallenge"`
	}
	if err := json.Unmarshal(event.Parameters, &asked); err != nil {
		return
	}
	answer := map[string]any{"response": "Default"}
	if asked.AuthChallenge.Source == "Proxy" && self.browser.proxy != nil {
		answer = map[string]any{
			"response": "ProvideCredentials",
			"username": self.browser.proxy.username,
			"password": self.browser.proxy.password,
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = self.browser.connection.call(ctx, sessionId, "Fetch.continueWithAuth", map[string]any{
		"requestId":             asked.RequestID,
		"authChallengeResponse": answer,
	}, nil)
}

// allowed says whether an address may be reached.
func (self *Context) allowed(address string) error {
	parsed, err := url.Parse(address)
	if err != nil {
		return err
	}
	switch parsed.Scheme {
	case "http", "https":
	case "about", "data", "blob":
		return nil
	default:
		return fmt.Errorf("browser: %s addresses are not followed", parsed.Scheme)
	}
	if self.browser.guard == nil {
		return nil
	}
	return self.browser.guard(parsed.Hostname())
}

func (self *Context) touch() {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.lastAt = time.Now()
}

// LastUsed is when the context last did anything, for the idle sweep.
func (self *Context) LastUsed() time.Time {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.lastAt
}

// Close discards the context and everything in it.
func (self *Context) Close() error {
	parts, isFirstClose := self.markClosed()
	if !isFirstClose {
		return nil
	}
	if parts.heldPasskey != nil {
		close(parts.heldPasskey.done)
	}
	if parts.filledWatch != nil {
		close(parts.filledWatch)
	}
	if parts.pageDone != nil {
		close(parts.pageDone)
	}
	self.browser.forgetContext(parts.contextId)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return self.browser.connection.call(ctx, "", "Target.disposeBrowserContext", map[string]any{"browserContextId": parts.contextId}, nil)
}

// markClosed closes the value once, and gives what its page had.
func (self *Context) markClosed() (pageParts, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.closed {
		return pageParts{}, false
	}
	self.closed = true
	parts := pageParts{contextId: self.contextId, filledWatch: self.filledWatch, pageDone: self.pageDone, heldPasskey: self.heldPasskey}
	self.heldPasskey = nil
	return parts, true
}

// Location is where a navigation ended.
type Location struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Status int    `json:"status,omitempty"`
}

// Navigate opens an address, after the guard, and waits for the page to
// load.
func (self *Context) Navigate(ctx context.Context, address string) (*Location, error) {
	self.touch()
	target, err := safefetch.ParseTarget(address)
	if err != nil {
		return nil, err
	}
	if err := self.allowed(target.String()); err != nil {
		return nil, err
	}
	var navigated struct {
		ErrorText string `json:"errorText"`
	}
	if err := self.call(ctx, "Page.navigate", map[string]any{"url": target.String()}, &navigated); err != nil {
		return nil, err
	}
	if navigated.ErrorText != "" {
		return nil, fmt.Errorf("browser: cannot open %s: %s", target, navigated.ErrorText)
	}
	_, _ = self.Wait(ctx, "load", "", 30*time.Second)
	return self.location(ctx)
}

func (self *Context) location(ctx context.Context) (*Location, error) {
	var location Location
	if err := self.evaluate(ctx, `({url: location.href, title: document.title})`, &location); err != nil {
		return nil, err
	}
	return &location, nil
}

// Snapshot is the page as the model reads it.
type Snapshot struct {
	Title     string `json:"title"`
	URL       string `json:"url"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

// Snapshot reads the page: interactive, with refs, or text.
func (self *Context) Snapshot(ctx context.Context, mode string, maximum int) (*Snapshot, error) {
	self.touch()
	if maximum <= 0 {
		maximum = 20000
	}
	if mode == "" {
		mode = "interactive"
	}
	var snapshot Snapshot
	if err := self.evaluate(ctx, fmt.Sprintf("(%s)(%q, %d, %t)", snapshotScript, mode, maximum, self.isLockedNow(ctx)), &snapshot); err != nil {
		return nil, err
	}
	return &snapshot, nil
}

// isLockedNow says a value was filled into the page it shows now. It asks the
// browser which document that is first (see CheckCurrentDocument); when the
// browser does not say, a page that was filled into is taken to be locked.
func (self *Context) isLockedNow(ctx context.Context) bool {
	if err := self.CheckCurrentDocument(ctx); err != nil {
		return true
	}
	return self.filled.IsLocked("")
}

// Screenshot is the viewport, or the whole page, as PNG.
func (self *Context) Screenshot(ctx context.Context, fullPage bool) ([]byte, error) {
	self.touch()
	parameters := map[string]any{"format": "png", "captureBeyondViewport": fullPage}
	var result struct {
		Data []byte `json:"data"`
	}
	if err := self.call(ctx, "Page.captureScreenshot", parameters, &result); err != nil {
		return nil, err
	}
	return result.Data, nil
}

// element is the script that finds an element by ref or selector.
// A selector that also matches hidden elements (a closed menu's button) means
// the first one that is drawn.
const element = `(function (ref, selector) {
  let node = null;
  if (ref) { node = (window.__teanodeRefs || new Map()).get(ref) || null; }
  else if (selector) {
    const matches = Array.from(document.querySelectorAll(selector));
    const isDrawn = (candidate) => { const style = getComputedStyle(candidate); if (style.visibility === 'hidden' || style.display === 'none' || candidate.hidden) return false; const box = candidate.getBoundingClientRect(); return box.width > 0 || box.height > 0; };
    node = matches.find(isDrawn) || matches[0] || null;
  }
  return node;
})`

// field is element for typing and choosing: a label stands for the field it
// labels.
const field = `(function (ref, selector) {
  const node = ` + element + `(ref, selector);
  return node instanceof HTMLLabelElement && node.control ? node.control : node;
})`

// Target describes how an action names its element: a ref from the last
// snapshot, or a selector.
type Target struct {
	Reference int    `json:"ref"`
	Selector  string `json:"selector"`
}

func (self *Context) elementCenter(ctx context.Context, where Target) (float64, float64, string, error) {
	var found struct {
		XCoordinate float64 `json:"x"`
		YCoordinate float64 `json:"y"`
		Name        string  `json:"name"`
		IsFound     bool    `json:"ok"`
	}
	script := fmt.Sprintf(`(function () {
  const node = %s(%d, %q);
  if (!node) return {ok: false};
  node.scrollIntoView({block: 'center', inline: 'center'});
  const rect = node.getBoundingClientRect();
  // While the page is locked, an input, a textarea or an editable region is
  // named by its label alone, never by what it holds (see snapshot.js).
  const isLocked = %t || !!window.__teanodeFilled;
  const holdsTypedText = node instanceof HTMLTextAreaElement || node.isContentEditable || (node instanceof HTMLInputElement && !['button', 'submit', 'reset', 'image', 'checkbox', 'radio'].includes((node.type || 'text').toLowerCase()));
  let isSecret = false;
  if (node instanceof HTMLInputElement) {
    try { isSecret = !!(window.__teanodeFilled && window.__teanodeFilled.has(node)); } catch (error) { isSecret = true; }
    let isMasked = false;
    try {
      const style = getComputedStyle(node);
      const mask = style.getPropertyValue('-webkit-text-security') || style.webkitTextSecurity || '';
      isMasked = mask !== '' && mask !== 'none';
    } catch (error) { isMasked = true; }
    isSecret = isSecret || isMasked || node.type.toLowerCase() === 'password' || /(^|\s)(current-password|new-password|one-time-code)(\s|$)/i.test(node.getAttribute('autocomplete') || '');
  }
  const label = node.getAttribute ? node.getAttribute('aria-label') : '';
  const name = ((isLocked && holdsTypedText ? label : (label || node.innerText || (isSecret ? '' : node.value) || node.textContent)) || '').trim().slice(0, 80);
  return {ok: true, x: rect.left + rect.width / 2, y: rect.top + rect.height / 2, name: node.tagName.toLowerCase() + (name ? ' "' + name + '"' : '')};
})()`, element, where.Reference, where.Selector, self.isLockedNow(ctx))
	if err := self.evaluate(ctx, script, &found); err != nil {
		return 0, 0, "", err
	}
	if !found.IsFound {
		return 0, 0, "", fmt.Errorf("browser: nothing matches ref %d / selector %q; take a snapshot first", where.Reference, where.Selector)
	}
	return found.XCoordinate, found.YCoordinate, found.Name, nil
}

// Click clicks an element and reports what it was and where the page
// went.
func (self *Context) Click(ctx context.Context, where Target) (string, *Location, error) {
	self.touch()
	xCoordinate, yCoordinate, name, err := self.elementCenter(ctx, where)
	if err != nil {
		return "", nil, err
	}
	for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		parameters := map[string]any{"type": kind, "x": xCoordinate, "y": yCoordinate, "button": "left", "clickCount": 1}
		if kind == "mouseMoved" {
			parameters["button"] = "none"
		}
		if err := self.call(ctx, "Input.dispatchMouseEvent", parameters, nil); err != nil {
			return "", nil, err
		}
	}
	time.Sleep(300 * time.Millisecond)
	location, err := self.location(ctx)
	return name, location, err
}

// Hover moves the pointer over an element.
func (self *Context) Hover(ctx context.Context, where Target) (string, error) {
	self.touch()
	xCoordinate, yCoordinate, name, err := self.elementCenter(ctx, where)
	if err != nil {
		return "", err
	}
	return name, self.call(ctx, "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": xCoordinate, "y": yCoordinate, "button": "none"}, nil)
}

// Type types into an element, whatever kind it is. It is the person's
// agent doing what they asked; what stands between it and a field is the
// card they answer, not a list of fields kept here.
func (self *Context) Type(ctx context.Context, where Target, text string, clearFirst, submit bool) error {
	self.touch()
	var prepared struct {
		IsFound     bool `json:"ok"`
		IsNotAField bool `json:"isNotAField"`
	}
	script := fmt.Sprintf(`(function () {
  const node = %s(%d, %q);
  if (!node) return {ok: false};
  // A checkbox, a button or a file takes no typed text. Anything else takes
  // it if it takes the focus: a field, an editable region, or a frame or a
  // component that hands the focus on to the editor inside it.
  const untyped = ['checkbox', 'radio', 'button', 'submit', 'reset', 'image', 'file', 'hidden', 'range', 'color'];
  if (node instanceof HTMLInputElement && untyped.includes((node.type || 'text').toLowerCase())) return {ok: false, isNotAField: true};
  const isField = node instanceof HTMLInputElement || node instanceof HTMLTextAreaElement || node.isContentEditable;
  // Whether anything else takes the focus is told only with the focus let
  // go first: a form that cannot take it would leave it on a field inside.
  if (!isField && document.activeElement && document.activeElement.blur) document.activeElement.blur();
  node.focus();
  const focused = document.activeElement;
  if (!isField && !(focused && focused !== document.body && (focused === node || node.contains(focused)))) return {ok: false, isNotAField: true};
  if (%t && 'value' in node) { node.value = ''; node.dispatchEvent(new Event('input', {bubbles: true})); }
  return {ok: true};
})()`, field, where.Reference, where.Selector, clearFirst)
	if err := self.evaluate(ctx, script, &prepared); err != nil {
		return err
	}
	if prepared.IsNotAField {
		return fmt.Errorf("browser: that is not a field to type into; take a snapshot and use the ref of the field itself")
	}
	if !prepared.IsFound {
		return fmt.Errorf("browser: nothing matches ref %d / selector %q; take a snapshot first", where.Reference, where.Selector)
	}
	if err := self.call(ctx, "Input.insertText", map[string]any{"text": text}, nil); err != nil {
		return err
	}
	if submit {
		return self.Press(ctx, "Enter")
	}
	return nil
}

// Select chooses an option of a select by value, text or index.
func (self *Context) Select(ctx context.Context, where Target, value string, index int) (string, error) {
	self.touch()
	var chosen struct {
		IsFound bool   `json:"ok"`
		Value   string `json:"value"`
	}
	script := fmt.Sprintf(`(function () {
  const node = %s(%d, %q);
  if (!node || node.tagName.toLowerCase() !== 'select') return {ok: false};
  const value = %q; const index = %d;
  let picked = null;
  for (const option of node.options) { if (option.value === value || option.text.trim() === value) { picked = option; break; } }
  if (!picked && index >= 0 && index < node.options.length) picked = node.options[index];
  if (!picked) return {ok: false};
  node.value = picked.value;
  node.dispatchEvent(new Event('input', {bubbles: true}));
  node.dispatchEvent(new Event('change', {bubbles: true}));
  return {ok: true, value: picked.text};
})()`, field, where.Reference, where.Selector, value, index)
	if err := self.evaluate(ctx, script, &chosen); err != nil {
		return "", err
	}
	if !chosen.IsFound {
		return "", fmt.Errorf("browser: no such option; take a snapshot to see them")
	}
	return chosen.Value, nil
}

// Press presses a key: Enter, Tab, Escape, ArrowDown, or a character.
func (self *Context) Press(ctx context.Context, key string) error {
	self.touch()
	codes := map[string]int{"Enter": 13, "Tab": 9, "Escape": 27, "Backspace": 8, "ArrowDown": 40, "ArrowUp": 38, "ArrowLeft": 37, "ArrowRight": 39, "PageDown": 34, "PageUp": 33, "Home": 36, "End": 35, "Delete": 46, "Space": 32}
	code, known := codes[key]
	parameters := map[string]any{"type": "keyDown", "key": key}
	if known {
		parameters["windowsVirtualKeyCode"] = code
		parameters["nativeVirtualKeyCode"] = code
		if key == "Enter" {
			parameters["text"] = "\r"
		}
	} else if len(key) == 1 {
		parameters["text"] = key
	}
	if err := self.call(ctx, "Input.dispatchKeyEvent", parameters, nil); err != nil {
		return err
	}
	return self.call(ctx, "Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": key}, nil)
}

// Scroll scrolls the page, or an element, by a number of viewports.
func (self *Context) Scroll(ctx context.Context, direction string, amount int, where Target) error {
	self.touch()
	if amount <= 0 {
		amount = 1
	}
	sign := 1
	if direction == "up" {
		sign = -1
	}
	script := fmt.Sprintf(`(function () {
  const node = %s(%d, %q) || window;
  const height = (node === window ? window.innerHeight : node.clientHeight) * %d * %d;
  if (node === window) window.scrollBy({top: height, behavior: 'instant'}); else node.scrollBy({top: height, behavior: 'instant'});
  return true;
})()`, element, where.Reference, where.Selector, sign, amount)
	return self.evaluate(ctx, script, nil)
}

// Wait waits for a load, a selector, or the network to go quiet, up to a
// timeout, and says what ended it.
func (self *Context) Wait(ctx context.Context, condition, selector string, timeout time.Duration) (string, error) {
	self.touch()
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		var ok bool
		script := ""
		switch condition {
		case "", "load", "navigation":
			script = `document.readyState === 'complete'`
		case "selector":
			script = fmt.Sprintf(`!!document.querySelector(%q)`, selector)
		case "network_idle":
			script = `document.readyState === 'complete' && (performance.getEntriesByType('resource').length === (window.__teanodeResources || 0) ? true : ((window.__teanodeResources = performance.getEntriesByType('resource').length), false))`
		case "timeout":
			time.Sleep(timeout)
			return "timeout", nil
		default:
			return "", fmt.Errorf("browser: %q is not something to wait for", condition)
		}
		if err := self.evaluate(ctx, script, &ok); err == nil && ok {
			return condition, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("browser: waited %s for %s", timeout, condition)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// backCommitWait is how long Back waits for the history to move to the entry
// it went back to.
var backCommitWait = 3 * time.Second

// Back goes to the previous page. It returns once the browser has moved to the
// previous entry of its history (the move itself is not instant: the old page
// stays the current document until the new one commits), so that whatever the
// caller does next acts on the page that was gone back to, not on the one that
// was left a moment before.
func (self *Context) Back(ctx context.Context) (*Location, error) {
	self.touch()
	var before *historyEntries
	if entries, err := self.history(ctx); err == nil && entries.currentIndex > 0 {
		before = entries
	}
	if err := self.evaluate(ctx, `history.back(); true`, nil); err != nil {
		return nil, err
	}
	if before != nil {
		deadline := time.Now().Add(backCommitWait)
		for time.Now().Before(deadline) {
			entries, err := self.history(ctx)
			if err == nil && entries.currentId != before.currentId {
				break
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(25 * time.Millisecond):
			}
		}
	}
	_, _ = self.Wait(ctx, "load", "", 15*time.Second)
	// The move may have brought back the document that was filled.
	_ = self.CheckCurrentDocument(ctx)
	return self.location(ctx)
}

// Evaluate runs an expression and returns its JSON value, bounded.
//
// A script is the agent's, and can leave a listener or a changed form behind
// that a later sign-in would feed, and a window, a worker or a handler that
// outlives its page. So the site it ran on is marked and is not filled until
// the browser is reset (see CheckNotScripted). The mark is made before the
// script and again after it returns, and for every document the page
// committed meanwhile: a page that is about to be replaced can run the script
// in the document that replaced it, which the first mark did not name.
func (self *Context) Evaluate(ctx context.Context, expression string, maximum int) (string, error) {
	self.touch()
	events, stopListening := self.browser.connection.listen(self.session())
	defer stopListening()
	self.noteScript(ctx)
	if self.beforeEvaluateForTests != nil {
		self.beforeEvaluateForTests()
	}
	defer func() {
		// The script's own context may be over; the mark still has to be made.
		markCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		self.noteScriptedNavigations(events)
		self.noteScript(markCtx)
	}()
	var value json.RawMessage
	if err := self.evaluate(ctx, expression, &value); err != nil {
		return "", err
	}
	text := string(value)
	if maximum > 0 && len(text) > maximum {
		text = text[:maximum] + "…"
	}
	return text, nil
}

// evaluate runs a script in the page and decodes its value.
func (self *Context) evaluate(ctx context.Context, expression string, result any) error {
	var evaluated struct {
		Result struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := self.call(ctx, "Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true, "awaitPromise": true}, &evaluated); err != nil {
		return err
	}
	if evaluated.ExceptionDetails != nil {
		description := evaluated.ExceptionDetails.Text
		if evaluated.ExceptionDetails.Exception != nil {
			description = evaluated.ExceptionDetails.Exception.Description
		}
		return fmt.Errorf("browser: the page threw: %s", description)
	}
	if result == nil || len(evaluated.Result.Value) == 0 {
		return nil
	}
	return json.Unmarshal(evaluated.Result.Value, result)
}

func (self *Context) call(ctx context.Context, method string, parameters any, result any) error {
	closed, sessionId := self.closedAndSession()
	if closed {
		return fmt.Errorf("browser: the page is closed")
	}
	return self.browser.connection.call(ctx, sessionId, method, parameters, result)
}

func (self *Context) closedAndSession() (bool, string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.closed, self.sessionId
}
