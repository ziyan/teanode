package agent

import (
	"context"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/browser"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The browser: one tool that drives a page, where the page opens being
// the choice. Headless is a Chrome the operator runs beside the server —
// a fresh, isolated context per turn, discarded when the turn ends, never
// signed in as anybody. A tab is the person's own, attached through the
// extension, for what needs their session. Either is used by any run,
// with or without the person there.

// browserRunner is the browser as one turn reaches it.
type browserRunner struct {
	agent *Agent

	mutex   sync.Mutex
	browser *browser.Browser
	page    *browser.Context
}

// browserFor is the turn's browser, opened on first use.
func (self *Agent) browserFor(ctx context.Context, run *AskRun) (*browser.Context, error) {
	runner := self.browserRunnerFor(run)
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	if runner.page != nil {
		return runner.page, nil
	}
	configuration := self.settings.Configuration()
	if !configuration.Agent.Browser.Enabled || configuration.Agent.Browser.CDPEndpoint == "" {
		return nil, errorprefix.Errorf("agent: no browser is configured on this server")
	}
	if !self.reserveContext(configuration) {
		return nil, errorprefix.Errorf("agent: the browser is busy with other runs; try again in a moment")
	}
	release := func() {
		self.contextsMutex.Lock()
		defer self.contextsMutex.Unlock()
		if self.contextsOpen > 0 {
			self.contextsOpen--
		}
	}
	opened, err := browser.Connect(ctx, &browser.Settings{
		Endpoint:     configuration.Agent.Browser.CDPEndpoint,
		AllowPrivate: configuration.Agent.PrivateAddressesAllowed(),
		ProxyListen:  configuration.Agent.Browser.ProxyListen,
	})
	if err != nil {
		release()
		return nil, err
	}
	page, err := opened.NewContext(ctx)
	if err != nil {
		_ = opened.Close()
		release()
		return nil, err
	}
	runner.browser = opened
	runner.page = page
	return page, nil
}

// browserRunnerFor is the run's browser runner, made on first use.
func (self *Agent) browserRunnerFor(run *AskRun) *browserRunner {
	run.mutex.Lock()
	defer run.mutex.Unlock()
	if run.browser == nil {
		run.browser = &browserRunner{agent: self}
	}
	return run.browser
}

// renderingPage is a page of its own for one read, in its own connection
// and context, counted under the same cap as the turns' pages. The function
// closes both and gives the place back.
func (self *Agent) renderingPage(ctx context.Context) (*browser.Context, func(), error) {
	configuration := self.settings.Configuration()
	if !configuration.Agent.Browser.Enabled || configuration.Agent.Browser.CDPEndpoint == "" {
		return nil, nil, errorprefix.Errorf("agent: no browser is configured on this server")
	}
	if !self.reserveContext(configuration) {
		return nil, nil, errorprefix.Errorf("agent: the browser is busy with other runs; try again in a moment")
	}
	opened, err := browser.Connect(ctx, &browser.Settings{
		Endpoint:     configuration.Agent.Browser.CDPEndpoint,
		AllowPrivate: configuration.Agent.PrivateAddressesAllowed(),
		ProxyListen:  configuration.Agent.Browser.ProxyListen,
	})
	if err != nil {
		self.releaseContext()
		return nil, nil, err
	}
	page, err := opened.NewContext(ctx)
	if err != nil {
		_ = opened.Close()
		self.releaseContext()
		return nil, nil, err
	}
	return page, func() {
		_ = opened.Close()
		self.releaseContext()
	}, nil
}

// releaseContext gives back a place reserveContext took.
func (self *Agent) releaseContext() {
	self.contextsMutex.Lock()
	defer self.contextsMutex.Unlock()
	if self.contextsOpen > 0 {
		self.contextsOpen--
	}
}

// reserveContext takes a place under config.BrowserMaxContexts, or says there is
// none: counted in the same breath as checked, so that several turns
// opening their first page at once cannot all find room.
func (self *Agent) reserveContext(configuration *config.Configuration) bool {
	limit := config.BrowserMaxContexts
	self.contextsMutex.Lock()
	defer self.contextsMutex.Unlock()
	if self.contextsOpen >= limit {
		return false
	}
	self.contextsOpen++
	return true
}

// close ends the turn's browser.
func (self *browserRunner) close() {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.browser == nil {
		return
	}
	_ = self.browser.Close()
	self.browser, self.page = nil, nil
	self.agent.contextsMutex.Lock()
	defer self.agent.contextsMutex.Unlock()
	if self.agent.contextsOpen > 0 {
		self.agent.contextsOpen--
	}
}

// idle says whether the turn's browser has sat unused past the timeout.
func (self *browserRunner) idle(timeout time.Duration) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.page != nil && time.Since(self.page.LastUsed()) > timeout
}

// sweepBrowsers closes the browsers of turns that sat idle.
func (self *Agent) sweepBrowsers() {
	timeout := config.BrowserIdleTimeout
	for _, run := range self.runsNow() {
		runner := run.openedBrowser()
		if runner != nil && runner.idle(timeout) {
			runner.close()
		}
	}
}

// runsNow is every run this instance holds.
func (self *Agent) runsNow() []*AskRun {
	self.runsMutex.Lock()
	defer self.runsMutex.Unlock()
	runs := make([]*AskRun, 0, len(self.runs))
	for _, run := range self.runs {
		runs = append(runs, run)
	}
	return runs
}

// openedBrowser is the run's browser runner, or nil.
func (self *AskRun) openedBrowser() *browserRunner {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.browser
}
