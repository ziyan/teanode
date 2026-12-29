package agent

import (
	"encoding/json"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/util/deferutil"
)

// Watching the person's browser, and taking it over. The dashboard's
// browser page opens a socket of its own and becomes a viewer: the tab it
// watches is streamed to it as pictures, and while the person has taken
// the tab over, what they click and type there is passed to the tab. The
// agent can still read a tab the person holds, but not act in it, until
// they hand it back. Watching alone changes nothing.
//
// What is watched and who holds it belong to the person, not to the
// extension's connection, so a browser that reconnects keeps its viewers
// and its controller; the room is kept per agent beside the tabs.

// TabViewer is one live view of the person's browser: the dashboard page.
type TabViewer interface {
	// Send writes a message the viewer must not miss: a refusal, a reply.
	Send(message []byte) error
	// SendState writes how things stand. A state the viewer has not been
	// sent yet is replaced by a newer one: only the latest matters.
	SendState(message []byte)
	// SendFrame writes a picture of the tab. A picture the viewer has not
	// been sent yet is replaced by a newer one rather than queued behind
	// it, so a slow viewer sees the tab as it is now, not as it was.
	SendFrame(message []byte)
}

// TabListing is one tab the agent may act in, as the extension reports it.
type TabListing struct {
	Tab       string `json:"tab"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	IsOwn     bool   `json:"isOwn"`
	IsCurrent bool   `json:"isCurrent"`
}

// The holders of a tab: the agent, or the person who took it over.
const (
	TabControllerAgent  = "agent"
	TabControllerPerson = "person"
)

// takeOverLapse is how long a tab the person took over stays theirs after
// their last view of it went away without handing it back: long enough to
// ride out a phone reconnecting, short enough that one which locked does
// not leave the agent refused for good.
const takeOverLapse = 30 * time.Second

// Casting is what a picture of a tab is asked for at: as big as a laptop
// screen, and a JPEG quality that keeps text readable at half the bytes.
const (
	castMaximumSide = 1280
	castQuality     = 60
)

// tabRoom is one person's viewers and who holds their tab.
type tabRoom struct {
	// tellMutex keeps the viewers' state messages in the order they were
	// made, and castMutex the extension's cast requests: each is held
	// from reading what to say to having said it, which never blocks.
	tellMutex sync.Mutex
	castMutex sync.Mutex

	mutex sync.Mutex
	// viewers are the open views, each with the tab it watches.
	viewers map[TabViewer]string
	// tabs is the extension's last word on what there is to watch.
	tabs []TabListing
	// controller is TabControllerAgent or TabControllerPerson.
	controller string
	// lapse turns a tab back to the agent once nobody watches it.
	lapse *time.Timer
	// lapseAfter is takeOverLapse, shortened by tests.
	lapseAfter time.Duration
	// casting are the tabs the extension was asked to stream.
	casting map[string]bool
	// strayStopAt is when the extension was last told to stop a stream
	// nobody asked for, by tab, so a burst of its pictures asks once.
	strayStopAt map[string]time.Time
	// emulation is the phone the person holds the tab from, which the tab
	// is laid out at the size of; nil while it is laid out as it is.
	emulation *tabEmulation
}

// tabEmulation is a tab laid out at the size of the phone holding it.
type tabEmulation struct {
	viewer TabViewer
	tab    string
	width  float64
	height float64
}

func newTabRoom() *tabRoom {
	return &tabRoom{viewers: map[TabViewer]string{}, controller: TabControllerAgent, lapseAfter: takeOverLapse, casting: map[string]bool{}, strayStopAt: map[string]time.Time{}}
}

// roomFor is the agent's room, made on first use.
func (self *Agent) roomFor(agentId string) *tabRoom {
	self.tabsMutex.Lock()
	defer self.tabsMutex.Unlock()
	if self.tabRooms == nil {
		self.tabRooms = map[string]*tabRoom{}
	}
	room := self.tabRooms[agentId]
	if room == nil {
		room = newTabRoom()
		self.tabRooms[agentId] = room
	}
	return room
}

// existingRoom is the agent's room, or nil when nobody ever watched.
func (self *Agent) existingRoom(agentId string) *tabRoom {
	self.tabsMutex.Lock()
	defer self.tabsMutex.Unlock()
	return self.tabRooms[agentId]
}

// castingTab is the attached browser when it can stream a tab, or nil.
func (self *Agent) castingTab(agentId string) *attachedTab {
	tab := self.tabFor(agentId)
	if tab == nil || !tab.canCast.Load() {
		return nil
	}
	return tab
}

// tabViewerState is what a viewer is told of how things stand.
type tabViewerState struct {
	Type        string       `json:"type"`
	IsConnected bool         `json:"isConnected"`
	CanCast     bool         `json:"canCast"`
	Tabs        []TabListing `json:"tabs"`
	Watching    string       `json:"watching,omitempty"`
	Controller  string       `json:"controller"`
}

// tellViewers sends every viewer how things stand. Called without the
// room's lock; a viewer's Send only queues, so this never waits on one.
func (self *Agent) tellViewers(agentId string) {
	defer deferutil.Recover()
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	room.tellMutex.Lock()
	defer room.tellMutex.Unlock()
	tab := self.tabFor(agentId)
	tabs, controller, viewers := room.current()
	if tab == nil {
		tabs = nil
	}
	for viewer, watching := range viewers {
		state := tabViewerState{
			Type: "state", IsConnected: tab != nil, CanCast: tab != nil && tab.canCast.Load(),
			Tabs: tabs, Watching: watching, Controller: controller,
		}
		if state.Tabs == nil {
			state.Tabs = []TabListing{}
		}
		message, _ := json.Marshal(state)
		viewer.SendState(message)
	}
}

// current is a copy of what the viewers are told.
func (self *tabRoom) current() ([]TabListing, string, map[TabViewer]string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	viewers := make(map[TabViewer]string, len(self.viewers))
	for viewer, watching := range self.viewers {
		viewers[viewer] = watching
	}
	return append([]TabListing{}, self.tabs...), self.controller, viewers
}

// AddTabViewer opens a view of the person's browser, watching nothing until
// the viewer says which tab.
func (self *Agent) AddTabViewer(agentId string, viewer TabViewer) {
	room := self.roomFor(agentId)
	room.addViewer(viewer)
	self.tellViewers(agentId)
}

// addViewer adds a view, which keeps a taken over tab from going back.
func (self *tabRoom) addViewer(viewer TabViewer) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.viewers[viewer] = ""
	self.stopLapseLocked()
}

// stopLapseLocked is called with the room's lock held.
func (self *tabRoom) stopLapseLocked() {
	if self.lapse != nil {
		self.lapse.Stop()
		self.lapse = nil
	}
}

// RemoveTabViewer closes a view. The last view of a tab stops its stream,
// and a tab the person holds goes back to the agent a while after the last
// view of all closed.
func (self *Agent) RemoveTabViewer(agentId string, viewer TabViewer) {
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	room.removeViewer(viewer)
	self.endEmulation(agentId, viewer)
	self.recast(agentId)
}

// removeViewer drops a view, and starts the wait that gives a taken over tab
// back when it was the last one.
func (self *tabRoom) removeViewer(viewer TabViewer) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	delete(self.viewers, viewer)
	if len(self.viewers) != 0 || self.controller != TabControllerPerson || self.lapse != nil {
		return
	}
	var lapse *time.Timer
	lapse = time.AfterFunc(self.lapseAfter, func() {
		if self.lapseUnwatched(&lapse) {
			// The phone's layout ended when its view closed.
			log.Noticef("a taken over tab went back to the agent: nobody was watching it")
		}
	})
	self.lapse = lapse
}

// lapseUnwatched gives the tab back to the agent if nobody watches it, and
// says whether it did. The timer is a pointer so it is read under the lock.
func (self *tabRoom) lapseUnwatched(lapse **time.Timer) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	// A timer stopped while this waited for the lock, or replaced by a
	// newer one, does nothing.
	if self.lapse != *lapse {
		return false
	}
	isLapsed := len(self.viewers) == 0 && self.controller == TabControllerPerson
	if isLapsed {
		self.controller = TabControllerAgent
	}
	self.lapse = nil
	return isLapsed
}

// WatchTab is a viewer saying which tab it watches: one the extension
// listed.
func (self *Agent) WatchTab(agentId string, viewer TabViewer, tab string) {
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	isOpen, isMoved := room.watch(viewer, tab)
	if !isOpen {
		return
	}
	if isMoved {
		self.endEmulation(agentId, viewer)
	}
	self.recast(agentId)
	self.tellViewers(agentId)
}

// watch points a view at a listed tab. It says whether the view is open, and
// whether it moved.
func (self *tabRoom) watch(viewer TabViewer, tab string) (bool, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if _, isOpen := self.viewers[viewer]; !isOpen {
		return false, false
	}
	isListed := false
	for _, listing := range self.tabs {
		if listing.Tab == tab {
			isListed = true
			break
		}
	}
	isMoved := isListed && self.viewers[viewer] != tab
	if isListed {
		self.viewers[viewer] = tab
	}
	return true, isMoved
}

// recast asks the extension to stream exactly the tabs somebody watches.
func (self *Agent) recast(agentId string) {
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	room.castMutex.Lock()
	defer room.castMutex.Unlock()
	tab := self.castingTab(agentId)
	starting, stopping, emulation := room.planCasts(tab != nil)
	for _, watching := range starting {
		tab.sendCast(watching, true)
		// A stream started again is laid out again: the new one starts as
		// the tab is.
		if emulation != nil && emulation.tab == watching {
			tab.sendEmulate(watching, emulation)
		}
	}
	for _, watching := range stopping {
		tab.sendCast(watching, false)
	}
}

// planCasts records the streams the viewers want as asked for, and says which
// to start and stop, and how the tab is laid out. With no browser to ask,
// none are: they start when one that can cast connects (castAgain).
func (self *tabRoom) planCasts(canAsk bool) ([]string, []string, *tabEmulation) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if !canAsk {
		self.casting = map[string]bool{}
		return nil, nil, nil
	}
	wanted := map[string]bool{}
	for _, watching := range self.viewers {
		if watching != "" {
			wanted[watching] = true
		}
	}
	var starting, stopping []string
	for watching := range wanted {
		if !self.casting[watching] {
			starting = append(starting, watching)
		}
	}
	for casting := range self.casting {
		if !wanted[casting] {
			stopping = append(stopping, casting)
		}
	}
	self.casting = wanted
	return starting, stopping, self.emulation
}

// castAgain asks a newly connected browser for the streams the viewers
// want: the old connection's streams ended with it.
func (self *Agent) castAgain(agentId string) {
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	room.forgetCasts()
	self.recast(agentId)
	self.tellViewers(agentId)
}

// forgetCasts forgets the streams asked of a connection that is gone.
func (self *tabRoom) forgetCasts() {
	self.castMutex.Lock()
	defer self.castMutex.Unlock()
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.casting = map[string]bool{}
}

// tabCastMessage asks the extension to stream a tab, or to stop.
type tabCastMessage struct {
	Type      string `json:"type"`
	Tab       int64  `json:"tab"`
	IsOn      bool   `json:"isOn"`
	MaxWidth  int    `json:"maxWidth,omitempty"`
	MaxHeight int    `json:"maxHeight,omitempty"`
	Quality   int    `json:"quality,omitempty"`
}

// tabEmulateMessage asks the extension to lay a tab out at a phone's size,
// or as it is.
type tabEmulateMessage struct {
	Type   string  `json:"type"`
	Tab    int64   `json:"tab"`
	IsOn   bool    `json:"isOn"`
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`
}

// sendEmulate asks the extension to lay a tab out at a phone's size, or as
// it is.
func (self *attachedTab) sendEmulate(tab string, emulation *tabEmulation) {
	number, err := strconv.ParseInt(tab, 10, 64)
	if err != nil {
		return
	}
	message := tabEmulateMessage{Type: "emulate", Tab: number}
	if emulation != nil {
		message.IsOn, message.Width, message.Height = true, emulation.width, emulation.height
	}
	encoded, _ := json.Marshal(message)
	_ = self.connection.Send(encoded)
}

// sendCast asks the extension to stream a tab or to stop. The extension
// numbers its tabs; the viewers name them as text.
func (self *attachedTab) sendCast(tab string, isOn bool) {
	number, err := strconv.ParseInt(tab, 10, 64)
	if err != nil {
		return
	}
	message := tabCastMessage{Type: "cast", Tab: number, IsOn: isOn}
	if isOn {
		message.MaxWidth, message.MaxHeight, message.Quality = castMaximumSide, castMaximumSide, castQuality
	}
	encoded, _ := json.Marshal(message)
	_ = self.connection.Send(encoded)
}

// tabFrameMessage is a picture of a tab, as a viewer is sent it: the JPEG,
// and the page's size in CSS pixels, which is what input is placed in.
type tabFrameMessage struct {
	Type   string  `json:"type"`
	Tab    string  `json:"tab"`
	Data   string  `json:"data"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// TabFrame is the extension sending a picture of a tab it streams: passed
// to every view of that tab, from the attached connection only.
func (self *Agent) TabFrame(agentId string, connection TabConnection, tab, data string, width, height float64) {
	attached := self.tabFor(agentId)
	if attached == nil || (connection != nil && attached.connection != connection) {
		return
	}
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	watchers, isStray := room.watchersOf(tab)
	if isStray {
		self.stopStray(room, attached, tab)
	}
	if len(watchers) == 0 {
		return
	}
	message, _ := json.Marshal(tabFrameMessage{Type: "frame", Tab: tab, Data: data, Width: width, Height: height})
	for _, viewer := range watchers {
		viewer.SendFrame(message)
	}
}

// watchersOf is the views of a tab, and whether its stream is one nobody
// asked for.
func (self *tabRoom) watchersOf(tab string) ([]TabViewer, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	var watchers []TabViewer
	for viewer, watching := range self.viewers {
		if watching == tab {
			watchers = append(watchers, viewer)
		}
	}
	return watchers, self.isStrayLocked(tab)
}

// isStrayLocked is called with the room's lock held.
func (self *tabRoom) isStrayLocked(tab string) bool {
	return !self.casting[tab] && time.Since(self.strayStopAt[tab]) > 5*time.Second
}

// stopStray stops a stream nobody asked for, left by a stop that crossed a
// start, once in a while rather than for every picture. It is decided again
// under the cast lock, so a start that came in meanwhile is not undone.
func (self *Agent) stopStray(room *tabRoom, attached *attachedTab, tab string) {
	room.castMutex.Lock()
	defer room.castMutex.Unlock()
	if room.markStrayStop(tab) {
		attached.sendCast(tab, false)
	}
}

// markStrayStop notes that a stray stream is being stopped, if it still is one.
func (self *tabRoom) markStrayStop(tab string) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	isStray := self.isStrayLocked(tab)
	if isStray {
		self.strayStopAt[tab] = time.Now()
	}
	return isStray
}

// UpdateTabList is the extension saying which tabs the agent may act in.
func (self *Agent) UpdateTabList(agentId string, tabs []TabListing) {
	room := self.roomFor(agentId)
	room.setTabs(tabs)
	self.recast(agentId)
	self.tellViewers(agentId)
}

// setTabs keeps the listed tabs.
func (self *tabRoom) setTabs(tabs []TabListing) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.tabs = append([]TabListing{}, tabs...)
	// A view of a tab that has gone watches nothing.
	for viewer, watching := range self.viewers {
		isListed := false
		for _, listing := range tabs {
			if listing.Tab == watching {
				isListed = true
				break
			}
		}
		if !isListed {
			self.viewers[viewer] = ""
		}
	}
}

// A phone's view is between these sizes, in CSS pixels: wider, the tab is
// laid out as it is; a size outside them is not one a tab can be laid out
// at. A change smaller than viewportChangeLeast, as a phone's address bar
// folding away makes, is not worth laying the tab out again for.
const (
	mobileWidthMost     = 700
	mobileWidthLeast    = 200
	mobileHeightLeast   = 200
	mobileHeightMost    = 4000
	viewportChangeLeast = 8
)

// SetTabViewport is the view that holds the tab saying how big it is: one
// as narrow as a phone's lays the tab out at its size, so the picture is
// readable there; a width of nothing, or a wide one, lays it out as it is.
// Only while the person holds the tab, and only for the tab this view
// watches.
func (self *Agent) SetTabViewport(agentId string, viewer TabViewer, width, height float64) {
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	room.castMutex.Lock()
	defer room.castMutex.Unlock()
	previous, next, isChanged := room.setViewport(viewer, width, height)
	if !isChanged {
		return
	}
	tab := self.castingTab(agentId)
	if tab == nil {
		return
	}
	if previous != nil && (next == nil || previous.tab != next.tab) {
		tab.sendEmulate(previous.tab, nil)
	}
	if next != nil {
		tab.sendEmulate(next.tab, next)
	}
}

// setViewport records the layout a view asks for. It gives the layout before,
// the one now, and whether the browser needs telling.
func (self *tabRoom) setViewport(viewer TabViewer, width, height float64) (*tabEmulation, *tabEmulation, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	watching, isOpen := self.viewers[viewer]
	previous := self.emulation
	var next *tabEmulation
	if isOpen && watching != "" && self.controller == TabControllerPerson && width >= mobileWidthLeast && width <= mobileWidthMost && height > 0 {
		next = &tabEmulation{viewer: viewer, tab: watching, width: width, height: min(max(height, mobileHeightLeast), mobileHeightMost)}
	}
	// Another view's phone is not this one's to undo, and a size barely
	// changed is the same size.
	if (next == nil && previous != nil && previous.viewer != viewer) || (next != nil && previous != nil && next.viewer == previous.viewer && next.tab == previous.tab &&
		math.Abs(next.width-previous.width) < viewportChangeLeast && math.Abs(next.height-previous.height) < viewportChangeLeast) {
		return previous, next, false
	}
	// Recorded whether or not the browser is there to be told: a browser
	// that connects later is laid out as it is now (recast).
	self.emulation = next
	return previous, next, true
}

// endEmulation lays the tab back out as it is, when the phone that held it
// let go, went, or stopped watching it; viewer nil ends it whoever set it.
func (self *Agent) endEmulation(agentId string, viewer TabViewer) {
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	room.castMutex.Lock()
	defer room.castMutex.Unlock()
	ended := room.takeEmulation(viewer)
	if ended == nil {
		return
	}
	if tab := self.castingTab(agentId); tab != nil {
		tab.sendEmulate(ended.tab, nil)
	}
}

// takeEmulation ends the layout a view set, or any with viewer nil, and gives
// what ended.
func (self *tabRoom) takeEmulation(viewer TabViewer) *tabEmulation {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	ended := self.emulation
	if ended == nil || (viewer != nil && ended.viewer != viewer) {
		return nil
	}
	self.emulation = nil
	return ended
}

// TabList is the tabs the extension last listed.
func (self *Agent) TabList(agentId string) []TabListing {
	room := self.existingRoom(agentId)
	if room == nil {
		return []TabListing{}
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	return append([]TabListing{}, room.tabs...)
}

// TakeOverTab gives the person control of their tab: the agent's acting
// calls are refused until they hand it back. A browser that cannot stream
// a tab cannot take their input either, so it is not taken over; it says
// whether it was.
func (self *Agent) TakeOverTab(agentId string) bool {
	if self.castingTab(agentId) == nil {
		return false
	}
	if self.roomFor(agentId).holdForPerson() {
		log.Noticef("the person took over their browser tab")
	}
	self.tellViewers(agentId)
	return true
}

// holdForPerson gives the person the tab, and says whether they did not have it.
func (self *tabRoom) holdForPerson() bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	isNewlyHeld := self.controller != TabControllerPerson
	self.controller = TabControllerPerson
	return isNewlyHeld
}

// CastEnded is the extension saying a stream ended on its own: Chrome let
// the debugger go, because the person at the machine cancelled it or
// opened the developer tools there. The views of that tab watch nothing
// rather than freeze on the last picture; watching it again asks again.
func (self *Agent) CastEnded(agentId string, connection TabConnection, tab string) {
	attached := self.tabFor(agentId)
	if attached == nil || (connection != nil && attached.connection != connection) {
		return
	}
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	room.endCast(tab)
	self.tellViewers(agentId)
}

// endCast forgets a stream that ended on its own.
func (self *tabRoom) endCast(tab string) {
	self.castMutex.Lock()
	defer self.castMutex.Unlock()
	self.mutex.Lock()
	defer self.mutex.Unlock()
	delete(self.casting, tab)
	// Chrome put the layout back with the debugger.
	if self.emulation != nil && self.emulation.tab == tab {
		self.emulation = nil
	}
	for viewer, watching := range self.viewers {
		if watching == tab {
			self.viewers[viewer] = ""
		}
	}
}

// HandBackTab gives the tab back to the agent. It says whether the person
// held it.
func (self *Agent) HandBackTab(agentId string) bool {
	room := self.existingRoom(agentId)
	if room == nil {
		return false
	}
	wasHeld := room.giveBack()
	if wasHeld {
		log.Noticef("the person handed their browser tab back")
	}
	self.endEmulation(agentId, nil)
	self.tellViewers(agentId)
	return wasHeld
}

// giveBack gives the tab to the agent, and says whether the person held it.
func (self *tabRoom) giveBack() bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	wasHeld := self.controller == TabControllerPerson
	self.controller = TabControllerAgent
	self.stopLapseLocked()
	return wasHeld
}

// IsTabTakenOver says whether the person holds their tab.
func (self *Agent) IsTabTakenOver(agentId string) bool {
	room := self.existingRoom(agentId)
	if room == nil {
		return false
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	return room.controller == TabControllerPerson
}

// TabInputMessage is what the person does in the tab they took over: a
// pointer moving or pressed, the wheel, a key, or text, as the DevTools
// protocol takes them. Read field by field and written again, so nothing
// but these reaches the extension.
type TabInputMessage struct {
	Type        string  `json:"type"`
	Tab         int64   `json:"tab"`
	Event       string  `json:"event,omitempty"`
	XCoordinate float64 `json:"x"`
	YCoordinate float64 `json:"y"`
	Button      string  `json:"button,omitempty"`
	ClickCount  int     `json:"clickCount,omitempty"`
	Modifiers   int     `json:"modifiers,omitempty"`
	DeltaX      float64 `json:"deltaX,omitempty"`
	DeltaY      float64 `json:"deltaY,omitempty"`
	Key         string  `json:"key,omitempty"`
	Code        string  `json:"code,omitempty"`
	KeyCode     int     `json:"keyCode,omitempty"`
	Text        string  `json:"text,omitempty"`
}

// tabInputTypes are the kinds of input a viewer may send.
var tabInputTypes = map[string]bool{"pointer": true, "wheel": true, "key": true, "text": true}

// TabInput passes what the person did in the picture to the tab the viewer
// watches, while they hold it; otherwise it is dropped.
func (self *Agent) TabInput(agentId string, viewer TabViewer, input TabInputMessage) {
	if !tabInputTypes[input.Type] {
		return
	}
	room := self.existingRoom(agentId)
	if room == nil {
		return
	}
	watching, isOpen, isHeld := room.viewing(viewer)
	if !isOpen || !isHeld || watching == "" {
		return
	}
	tab := self.castingTab(agentId)
	if tab == nil {
		return
	}
	number, err := strconv.ParseInt(watching, 10, 64)
	if err != nil {
		return
	}
	input.Tab = number
	encoded, _ := json.Marshal(input)
	_ = tab.connection.Send(encoded)
}

// viewing is what a view watches, whether it is open, and whether the person
// holds the tab.
func (self *tabRoom) viewing(viewer TabViewer) (string, bool, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	watching, isOpen := self.viewers[viewer]
	return watching, isOpen, self.controller == TabControllerPerson
}
