package agent

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/browser"
)

// The tab relay: the person's own browser tab, attached through the
// extension over the server's websocket. The extension does the acting in
// the page; the server only carries a request across and waits for the
// answer (device.go). Ask only — nobody is watching a run with nobody
// present — and the refusals that matter are the extension's, not the
// model's.

// TabConnection is what the relay needs of the extension's websocket.
type TabConnection = DeviceConnection

// tabMessage is what goes over the relay, either way.
type tabMessage = deviceMessage

// attachedTab is one person's browser, connected through the extension:
// with a tab the actions go to, or, until the agent opens one or the person
// attaches one, with none.
type attachedTab struct {
	*deviceLink
	title string
	url   string

	// agent and agentId find the person's room, which says whether they
	// have taken the tab over.
	agent   *Agent
	agentId string
	// canCast says the extension can stream a tab's picture and take the
	// person's input (protocol 4).
	canCast atomic.Bool
	// canFillPasswords says the extension fills a login or a one-time code
	// from arguments the server builds (protocol 5).
	canFillPasswords atomic.Bool
	// filled is what the agent's sign-ins put into the person's browser.
	// It belongs to the agent, not to this connection: see
	// Agent.filledByAgent.
	filled *browser.FilledValues
	// currentTab is the number the extension gave the tab the actions go to.
	currentTab atomic.Value

	// serverHost is the host the browser reached this server by, from the
	// request that opened the socket (a string).
	serverHost atomic.Value

	// hasTab says there is a tab the actions go to: the person's own,
	// attached, or one the agent opened. Read by the tool while the socket
	// says otherwise.
	hasTab atomic.Bool

	// requests are the requests the tab's events have shown, which decide
	// what the agent is shown of what the page asked the network for.
	requests tools.RequestLedger
}

// AttachTab records a person's tab; a second attach replaces the first.
func (self *Agent) AttachTab(agentId string, connection TabConnection, title, url string) {
	self.ConnectBrowser(agentId, connection, title, url, true)
}

// ConnectBrowser records a person's browser, connected through the
// extension, with a tab to act in or with none yet; a second connection
// replaces the first.
func (self *Agent) ConnectBrowser(agentId string, connection TabConnection, title, url string, hasTab bool) {
	self.tabsMutex.Lock()
	defer self.tabsMutex.Unlock()
	if self.tabs == nil {
		self.tabs = map[string]*attachedTab{}
	}
	// A tab replacing another answers for nothing the other was asked:
	// whoever waits on the old one is told it went.
	if previous := self.tabs[agentId]; previous != nil {
		previous.drop()
	}
	connected := &attachedTab{deviceLink: newDeviceLink("the person's browser", connection), title: title, url: url, agent: self, agentId: agentId, filled: self.filledValuesLocked(agentId)}
	// A browser that connects numbers its commits from the start again.
	connected.filled.ResetCommitCounts()
	connected.hasTab.Store(hasTab)
	self.tabs[agentId] = connected
	if self.tabsConnected != nil {
		close(self.tabsConnected)
	}
	self.tabsConnected = make(chan struct{})
	// Whoever watches is told the browser is back, after the lock.
	go self.tellViewers(agentId)
}

// filledValuesLocked is what the agent's sign-ins put into this person's
// browser, made when there is none. The caller holds tabsMutex.
func (self *Agent) filledValuesLocked(agentId string) *browser.FilledValues {
	if self.filledByAgent == nil {
		self.filledByAgent = map[string]*browser.FilledValues{}
	}
	if self.filledByAgent[agentId] == nil {
		self.filledByAgent[agentId] = &browser.FilledValues{}
	}
	return self.filledByAgent[agentId]
}

// SetCurrentTab is the browser saying which of its tabs the actions go to.
func (self *Agent) SetCurrentTab(agentId string, tab string) {
	if found := self.tabFor(agentId); found != nil {
		found.NoteCurrentTab(tab)
	}
}

// TabCommitted is the browser on this connection saying a tab committed a new
// document, which is what ends a lock on a tab the agent filled a password
// into (see browser.FilledValues).
func (self *Agent) TabCommitted(agentId string, connection TabConnection, tab string, commit browser.Commit) {
	found := self.tabFor(agentId)
	if found == nil || (connection != nil && found.connection != connection) {
		return
	}
	found.filled.Committed(tab, commit)
}

// SetBrowserCanCast is the browser on this connection saying it can stream
// a tab's picture; the viewers' streams are asked of it again.
func (self *Agent) SetBrowserCanCast(agentId string, connection TabConnection, canCast bool) {
	tab := self.tabFor(agentId)
	if tab == nil || (connection != nil && tab.connection != connection) {
		return
	}
	tab.canCast.Store(canCast)
	self.castAgain(agentId)
}

// SetBrowserCanFillPasswords is the browser on this connection saying it
// fills a login or a one-time code the server hands it, which the agent's
// sign-in with Passwords in the person's tab needs.
func (self *Agent) SetBrowserCanFillPasswords(agentId string, connection TabConnection, canFillPasswords bool) {
	tab := self.tabFor(agentId)
	if tab == nil || (connection != nil && tab.connection != connection) {
		return
	}
	tab.canFillPasswords.Store(canFillPasswords)
}

// SetBrowserServerHost records the host the person's browser reached this
// server by, taken from the request that opened its socket. The browser
// tool refuses to drive a tab on that host, whatever name the configuration
// gives the server.
func (self *Agent) SetBrowserServerHost(agentId string, connection TabConnection, host string) {
	tab := self.tabFor(agentId)
	if tab == nil || (connection != nil && tab.connection != connection) {
		return
	}
	tab.serverHost.Store(host)
}

// reconnectedTab waits up to wait for a person's browser to be connected
// through another connection than the one behind dropped, and is that
// connection, or nil when none came in time. It never connects anything:
// the extension puts its own connection back when it drops.
func (self *Agent) reconnectedTab(ctx context.Context, agentId string, dropped tools.Tab, wait time.Duration) tools.Tab {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		current, connected := self.tabAndConnectSignal(agentId)
		if current != nil && tools.Tab(current) != dropped {
			return current
		}
		select {
		case <-connected:
		case <-timer.C:
			return nil
		case <-ctx.Done():
			return nil
		}
	}
}

// tabAndConnectSignal reads both at once, so a tab connecting between them
// is not missed.
func (self *Agent) tabAndConnectSignal(agentId string) (*attachedTab, chan struct{}) {
	self.tabsMutex.Lock()
	defer self.tabsMutex.Unlock()
	if self.tabsConnected == nil {
		self.tabsConnected = make(chan struct{})
	}
	return self.tabs[agentId], self.tabsConnected
}

// SetTabHeld is the browser saying whether it has a tab the actions go to.
func (self *Agent) SetTabHeld(agentId string, hasTab bool) {
	self.tabsMutex.Lock()
	defer self.tabsMutex.Unlock()
	if tab := self.tabs[agentId]; tab != nil {
		tab.hasTab.Store(hasTab)
	}
}

// UpdateTab is the tab saying where it went.
func (self *Agent) UpdateTab(agentId, title, url string) {
	self.tabsMutex.Lock()
	defer self.tabsMutex.Unlock()
	if tab := self.tabs[agentId]; tab != nil {
		tab.title, tab.url = title, url
	}
}

// DetachTab forgets a person's tab, if this connection is the one attached.
func (self *Agent) DetachTab(agentId string, connection TabConnection) {
	self.tabsMutex.Lock()
	defer self.tabsMutex.Unlock()
	if tab := self.tabs[agentId]; tab != nil && (connection == nil || tab.connection == connection) {
		tab.drop()
		delete(self.tabs, agentId)
		go self.tellViewers(agentId)
	}
}

// TabAnswered is the extension answering a request: the extension on this
// connection, so that a replaced tab's late answers reach nobody.
func (self *Agent) TabAnswered(agentId string, connection TabConnection, id int64, ok bool, data json.RawMessage, failure string) {
	if tab := self.tabFor(agentId); tab != nil && (connection == nil || tab.connection == connection) {
		tab.answered(id, ok, data, failure)
	}
}

func (self *Agent) tabFor(agentId string) *attachedTab {
	self.tabsMutex.Lock()
	defer self.tabsMutex.Unlock()
	return self.tabs[agentId]
}

// TabAttached says whether a person has a tab to act in, for the API.
func (self *Agent) TabAttached(agentId string) (bool, string, string) {
	tab := self.tabFor(agentId)
	if tab == nil || !tab.HasTab() {
		return false, "", ""
	}
	return true, tab.title, tab.url
}

// BrowserConnected says whether a person's browser is connected through the
// extension, with a tab to act in or not.
func (self *Agent) BrowserConnected(agentId string) bool {
	return self.tabFor(agentId) != nil
}

// Title and URL are what the tab said it shows, for the tool and the
// overlay.
func (self *attachedTab) Title() string { return self.title }
func (self *attachedTab) URL() string   { return self.url }

// HasTab says whether there is a tab the actions go to.
func (self *attachedTab) HasTab() bool {
	return self.hasTab.Load()
}

// IsWatchable says whether the browser can stream a tab to the dashboard
// and take the person's input there: an extension of protocol 4.
func (self *attachedTab) IsWatchable() bool {
	return self.canCast.Load()
}

// CanFillPasswords says whether the browser fills a login or a one-time code
// the server hands it: an extension of protocol 5.
func (self *attachedTab) CanFillPasswords() bool {
	return self.canFillPasswords.Load()
}

// Filled is what the agent's sign-ins put into the person's browser.
func (self *attachedTab) Filled() *browser.FilledValues {
	return self.filled
}

// CurrentTabID is the number of the tab the actions go to, as the extension
// last said, or empty.
func (self *attachedTab) CurrentTabID() string {
	tab, _ := self.currentTab.Load().(string)
	return tab
}

// NoteCurrentTab records the tab the actions now go to.
func (self *attachedTab) NoteCurrentTab(tab string) {
	self.currentTab.Store(tab)
}

// IsTakenOver says whether the person has taken their tab over from the
// dashboard: the agent may read it but not act in it.
func (self *attachedTab) IsTakenOver() bool {
	return self.agent != nil && self.agent.IsTabTakenOver(self.agentId)
}

// ServerHost is the host the browser reached this server by, or "".
func (self *attachedTab) ServerHost() string {
	host, _ := self.serverHost.Load().(string)
	return host
}

// WatchedRequests are the requests this connection has shown so far.
func (self *attachedTab) WatchedRequests() *tools.RequestLedger {
	return &self.requests
}

// ListedTabs are the tabs the extension last listed, with their addresses.
func (self *attachedTab) ListedTabs() []tools.TabAddress {
	if self.agent == nil {
		return nil
	}
	room := self.agent.existingRoom(self.agentId)
	if room == nil {
		return nil
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	listed := make([]tools.TabAddress, 0, len(room.tabs))
	for _, tab := range room.tabs {
		listed = append(listed, tools.TabAddress{Tab: tab.Tab, Title: tab.Title, URL: tab.URL, IsOwn: tab.IsOwn, IsCurrent: tab.IsCurrent})
	}
	return listed
}
