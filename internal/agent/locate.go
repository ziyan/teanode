package agent

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/place"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

var _ tools.Locating = (*AskRun)(nil)

// locationWait is how long a location call waits for the browser. The
// first time, the browser asks the person whether the dashboard may know
// where they are, and that question waits on them.
const locationWait = time.Minute

// LocationAnswer is what the browser says to a location call: where it
// is, or, in ErrorMessage, why it cannot say.
type LocationAnswer struct {
	LatitudeDegrees  float64   `json:"latitudeDegrees"`
	LongitudeDegrees float64   `json:"longitudeDegrees"`
	AccuracyMeters   float64   `json:"accuracyMeters"`
	MeasuredAt       time.Time `json:"measuredAt"`
	ErrorMessage     string    `json:"errorMessage,omitempty"`
}

// CanLocate says whether this turn has a browser or app to ask where the person
// is (tools.Locating): one written in the dashboard in a browser or in the
// app, with somebody present.
func (self *AskRun) CanLocate() bool {
	return !self.settings.Headless && surfaceOf(self.settings.Surface).canLocate
}

// Locate asks the browser the person is writing in where it is
// (tools.Locating): the drawer that sent the turn answers the event with
// AnswerLocation. A turn not written in the dashboard in a browser has
// none to ask, and says so; the location tool then answers from the positions
// kept (CanLocate), and a subagent's turn is not one.
func (self *AskRun) Locate(ctx context.Context, callId string) (*tools.BrowserLocation, error) {
	if self.settings.Headless || !surfaceOf(self.settings.Surface).canLocate {
		where := strings.TrimSpace(self.settings.Surface)
		if self.settings.Headless || where == "" || isWokenSurface(where) {
			where = "nobody is writing to you now"
		} else {
			where = "this turn came through the " + where
		}
		return nil, errorprefix.Errorf("agent: location_unavailable: the location comes from the browser the person chats with you in, and they are not chatting in the dashboard in a browser (%s). Ask them where they are if it matters", where)
	}
	channel := make(chan string, 1)
	self.awaitLocation(callId, channel)
	defer func() {
		self.mutex.Lock()
		defer self.mutex.Unlock()
		delete(self.locations, callId)
	}()
	self.emit(Event{Kind: EventLocate, CallID: callId, Tool: "location", DrawerID: self.settings.DrawerID})
	timer := time.NewTimer(locationWait)
	defer timer.Stop()
	select {
	case said, ok := <-channel:
		if !ok {
			return nil, errorprefix.Errorf("agent: location_unavailable: the turn ended before the browser answered")
		}
		return locationFrom(said)
	case <-timer.C:
		return nil, errorprefix.Errorf("agent: location_unavailable: the browser did not answer within %s; the dashboard may have been closed, or the person has not answered the browser's question whether to share their location. Ask them where they are if it matters", locationWait)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// awaitLocation keeps where the browser's answer to a call goes.
func (self *AskRun) awaitLocation(callId string, channel chan string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.locations == nil {
		self.locations = map[string]chan string{}
	}
	self.locations[callId] = channel
}

// AnswerLocation is the browser's answer to a location call, as
// LocationAnswer's JSON. It says whether a call was waiting for it. A
// message handed to a running turn follows that turn's events under its
// own id, so its answer goes on to the turn that asked.
func (self *AskRun) AnswerLocation(callId, said string) bool {
	channel, ok := self.takeLocation(callId)
	if !ok {
		if into := self.steeredInto; into != nil {
			return into.AnswerLocation(callId, said)
		}
		return false
	}
	channel <- said
	return true
}

// takeLocation is the call waiting for a location, no longer waiting.
func (self *AskRun) takeLocation(callId string) (chan string, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	channel, ok := self.locations[callId]
	if ok {
		delete(self.locations, callId)
	}
	return channel, ok
}

// locationFrom reads the browser's answer, refusing one that is not a
// place on the earth.
func locationFrom(said string) (*tools.BrowserLocation, error) {
	var answer LocationAnswer
	if err := json.Unmarshal([]byte(said), &answer); err != nil {
		return nil, errorprefix.Errorf("agent: location_unavailable: the browser's answer could not be read")
	}
	if message := strings.TrimSpace(answer.ErrorMessage); message != "" {
		return nil, errorprefix.Errorf("agent: location_unavailable: the browser could not say where it is (%s). Ask the person where they are if it matters", cutMarked(message, 200))
	}
	if !place.IsOnEarth(answer.LatitudeDegrees, answer.LongitudeDegrees) || answer.AccuracyMeters < 0 || math.IsNaN(answer.AccuracyMeters) {
		return nil, errorprefix.Errorf("agent: location_unavailable: the browser answered with a place that is not on the earth")
	}
	return &tools.BrowserLocation{
		LatitudeDegrees:  answer.LatitudeDegrees,
		LongitudeDegrees: answer.LongitudeDegrees,
		AccuracyMeters:   answer.AccuracyMeters,
		MeasuredAt:       answer.MeasuredAt,
	}, nil
}
