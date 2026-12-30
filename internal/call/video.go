package call

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"

	"github.com/ziyan/teanode/internal/util/deferutil"
)

// Pictures go through the server in two sizes. A device sends its camera
// twice (simulcast), whole and as a small copy, each a layer named by its
// RTP stream id. Each person watching is sent one layer of each camera: the
// whole picture of the person they feature (whoever they chose, or else
// whoever is speaking) and the small copy of everybody else's, unless so few
// cameras are on that every picture can be whole. A device that sends one
// layer only, with no name, is sent as it is to everybody.

const (
	// layerWhole and layerSmall are the stream ids devices give the two
	// sizes of their camera.
	layerWhole = "f"
	layerSmall = "q"

	// frameTicks is a frame at 30 a second on the 90 kHz clock of video, the
	// gap left between the last packet of one layer and the first of the next
	// a person is switched to.
	frameTicks = 3000

	// pictureAskedEvery is how often a person waiting for the other layer
	// asks again for the whole picture it starts with, in case the request
	// was lost.
	pictureAskedEvery = time.Second

	// layerSilentAfter is how long a layer may send nothing before it is
	// taken to have stopped: a device short of bandwidth stops sending its
	// whole picture, and whoever was sent it is moved to the small one until
	// it comes back.
	layerSilentAfter = 1500 * time.Millisecond

	// videoClockRate is the clock of video timestamps, ticks a second.
	videoClockRate = 90000
)

// wholePicturesMost is how many of the others' cameras a person is sent
// whole before only the featured one is. A variable for tests.
var wholePicturesMost = 3

// forwardedVideo is one person's camera, in the layers their device sends,
// going on to everybody else; each watcher has their own way out, since each
// may be sent another layer.
type forwardedVideo struct {
	fromUserId string
	publisher  *webrtc.PeerConnection
	codec      webrtc.RTPCodecCapability

	mutex    sync.RWMutex
	layers   map[string]*videoLayer
	watchers map[string]*videoWatcher
	// watcherList is the watchers as a list, made anew whenever one comes or
	// goes, so that a packet is sent to them with the mutex let go: a write
	// to a slow connection can block, and nothing else of the room should
	// wait for it.
	watcherList []*videoWatcher
}

// videoLayer is one layer of a camera, and when a packet of it last came.
type videoLayer struct {
	remote       *webrtc.TrackRemote
	heardAtNanos atomic.Int64
}

// isLive says the layer sent something within layerSilentAfter.
func (self *videoLayer) isLive(now time.Time) bool {
	return now.Sub(time.Unix(0, self.heardAtNanos.Load())) <= layerSilentAfter
}

// listWatchers makes watcherList again; the video's mutex is held to write.
func (self *forwardedVideo) listWatchers() {
	list := make([]*videoWatcher, 0, len(self.watchers))
	for _, watcher := range self.watchers {
		list = append(list, watcher)
	}
	self.watcherList = list
}

func (self *forwardedVideo) removeWatcher(userId string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	delete(self.watchers, userId)
	self.listWatchers()
}

func (self *forwardedVideo) addWatcher(watcher *videoWatcher) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.watchers[watcher.userId] = watcher
	self.listWatchers()
}

// takeWatchers removes every watcher and hands them over.
func (self *forwardedVideo) takeWatchers() map[string]*videoWatcher {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	watchers := self.watchers
	self.watchers = map[string]*videoWatcher{}
	self.listWatchers()
	return watchers
}

func (self *forwardedVideo) watcherOf(userId string) *videoWatcher {
	self.mutex.RLock()
	defer self.mutex.RUnlock()
	return self.watchers[userId]
}

func (self *forwardedVideo) currentWatchers() []*videoWatcher {
	self.mutex.RLock()
	defer self.mutex.RUnlock()
	return self.watcherList
}

func (self *forwardedVideo) layerNamed(name string) *videoLayer {
	self.mutex.RLock()
	defer self.mutex.RUnlock()
	return self.layers[name]
}

// setLayer takes a layer that started.
func (self *forwardedVideo) setLayer(name string, layer *videoLayer) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	// A layer started again on a stream of its own starts its own count:
	// whoever was sent the old one waits for a whole picture of this one.
	if replaced := self.layers[name]; replaced != nil {
		for _, watcher := range self.watchers {
			watcher.forgetLayer(name)
		}
	}
	self.layers[name] = layer
}

// dropLayer removes an ended layer unless another took its name, and says
// whether the camera has none left.
func (self *forwardedVideo) dropLayer(name string, layer *videoLayer) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.layers[name] == layer {
		delete(self.layers, name)
	}
	return len(self.layers) == 0
}

// videoWatcher is the way a camera goes to one person: the track the server
// sends them, the layer they should be sent, the layer they are sent, and
// what keeps the packets they get in one unbroken sequence when the layer
// changes under them.
type videoWatcher struct {
	userId string
	local  *webrtc.TrackLocalStaticRTP
	sender *webrtc.RTPSender

	mutex sync.Mutex
	// preferredLayer is the layer chooseLayers asked for; wantedLayer the
	// one the watcher is moved to, which is another while the preferred one
	// is silent; sentLayer the one sent now.
	preferredLayer  string
	hasWanted       bool
	wantedLayer     string
	sentLayer       string
	isLayerSent     bool
	hasSent         bool
	lastSequence    uint16
	lastTimestamp   uint32
	lastSentAt      time.Time
	sequenceOffset  uint16
	timestampOffset uint32
	pictureAskedAt  time.Time
}

// setWanted notes the layer preferred and the one to move to, and says whether
// to ask the camera for a whole picture of it.
func (self *videoWatcher) setWanted(preferred, available string) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.preferredLayer = preferred
	isNewlyWanted := !self.hasWanted || self.wantedLayer != available
	self.wantedLayer, self.hasWanted = available, true
	isWaiting := !self.isLayerSent || self.sentLayer != available
	shouldAsk := isNewlyWanted && isWaiting
	if shouldAsk {
		self.pictureAskedAt = time.Now()
	}
	return shouldAsk
}

// noteAsked notes that a picture is asked for now, and returns the layer it is
// of.
func (self *videoWatcher) noteAsked() string {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.pictureAskedAt = time.Now()
	return self.wantedLayer
}

func (self *videoWatcher) preference() (string, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.preferredLayer, self.hasWanted
}

// isAskDue says whether the watcher has waited long enough to ask again.
func (self *videoWatcher) isAskDue(now time.Time) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return (!self.isLayerSent || self.sentLayer != self.wantedLayer) && now.Sub(self.pictureAskedAt) >= pictureAskedEvery
}

// forgetLayer makes a watcher sent this layer wait for it anew.
func (self *videoWatcher) forgetLayer(layer string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.isLayerSent && self.sentLayer == layer {
		self.isLayerSent, self.hasWanted = false, false
	}
}

// layerOf is the layer a layer's track carries: its stream id, or none for
// a device that sends one.
func layerOf(remote *webrtc.TrackRemote) string {
	return strings.TrimSpace(remote.RID())
}

// availableLayer is the layer to send of those the camera has: the one
// preferred while it is sending, or else another that is, or the preferred
// one all the same when none is (a camera turned off sends nothing at all).
// The video's mutex is held.
func (self *forwardedVideo) availableLayer(preferred string, now time.Time) (string, bool) {
	if layer, ok := self.layers[preferred]; ok && layer.isLive(now) {
		return preferred, true
	}
	// The other named layer, or the one a device with a single layer sends.
	for _, each := range []string{layerSmall, layerWhole, ""} {
		if layer, ok := self.layers[each]; ok && layer.isLive(now) {
			return each, true
		}
	}
	if _, ok := self.layers[preferred]; ok {
		return preferred, true
	}
	for _, each := range []string{layerSmall, layerWhole, ""} {
		if _, ok := self.layers[each]; ok {
			return each, true
		}
	}
	for each := range self.layers {
		return each, true
	}
	return "", false
}

// want sets the layer a watcher should be sent, and asks the camera for the
// whole picture that layer starts with when it changes.
func (self *forwardedVideo) want(watcher *videoWatcher, preferred string) {
	available, remote, ok := self.availableRemote(preferred, time.Now())
	if !ok {
		return
	}
	shouldAsk := watcher.setWanted(preferred, available)
	if shouldAsk && remote != nil {
		self.askPicture(remote)
	}
}

// availableRemote is availableLayer and the track that carries it.
func (self *forwardedVideo) availableRemote(preferred string, now time.Time) (string, *webrtc.TrackRemote, bool) {
	self.mutex.RLock()
	defer self.mutex.RUnlock()
	available, ok := self.availableLayer(preferred, now)
	var remote *webrtc.TrackRemote
	if layer := self.layers[available]; layer != nil {
		remote = layer.remote
	}
	return available, remote, ok
}

// askPicture asks the camera for a whole picture of one layer.
func (self *forwardedVideo) askPicture(remote *webrtc.TrackRemote) {
	_ = self.publisher.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: uint32(remote.SSRC())}})
}

// askPictureFor asks again for the whole picture a watcher waits for, or
// for the layer it is sent when it lost one.
func (self *forwardedVideo) askPictureFor(watcher *videoWatcher) {
	found := self.layerNamed(watcher.noteAsked())
	if found != nil {
		self.askPicture(found.remote)
	}
}

// askPicturesStillWaited moves each watcher off a layer that stopped, and
// back to it once it sends again, and asks again for the pictures watchers
// have waited for longer than pictureAskedEvery.
func (self *forwardedVideo) askPicturesStillWaited(now time.Time) {
	for _, watcher := range self.currentWatchers() {
		preferred, hasWanted := watcher.preference()
		if hasWanted {
			self.want(watcher, preferred)
		}
		if watcher.isAskDue(now) {
			self.askPictureFor(watcher)
		}
	}
}

// send passes a packet of one layer to everybody who is sent that layer, and
// moves anybody who wants it over to it when the packet starts a whole
// picture.
func (self *forwardedVideo) send(layer string, from *videoLayer, packet *rtp.Packet) {
	now := time.Now()
	from.heardAtNanos.Store(now.UnixNano())
	isPictureStart := isWholePictureStart(self.codec.MimeType, packet.Payload)
	for _, watcher := range self.currentWatchers() {
		outgoing, ok := watcher.rewrite(layer, packet, isPictureStart, now)
		if !ok {
			continue
		}
		_ = watcher.local.WriteRTP(outgoing)
	}
}

// rewrite is the packet as the watcher is sent it, or false when it is not
// sent this layer. The sequence numbers and times carry on from the last
// packet sent, whichever layer that came from, so a switch looks to the
// watcher's device like the next frame.
func (self *videoWatcher) rewrite(layer string, packet *rtp.Packet, isPictureStart bool, now time.Time) (*rtp.Packet, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if !self.isLayerSent || self.sentLayer != layer {
		if self.wantedLayer != layer || !isPictureStart {
			return nil, false
		}
		if self.hasSent {
			// The next picture comes as long after the last as the wait
			// for it took, a frame at least.
			gapTicks := uint32(frameTicks)
			if elapsed := now.Sub(self.lastSentAt); elapsed > 0 {
				gapTicks = max(gapTicks, uint32(elapsed.Seconds()*videoClockRate))
			}
			self.sequenceOffset = self.lastSequence + 1 - packet.SequenceNumber
			self.timestampOffset = self.lastTimestamp + gapTicks - packet.Timestamp
		} else {
			self.sequenceOffset, self.timestampOffset = 0, 0
		}
		self.sentLayer, self.isLayerSent = layer, true
	}
	header := packet.Header
	header.SequenceNumber = packet.SequenceNumber + self.sequenceOffset
	header.Timestamp = packet.Timestamp + self.timestampOffset
	// The sending device's header extensions are numbered for its own
	// connection, not the watcher's.
	header.Extension, header.Extensions, header.ExtensionProfile = false, nil, 0
	// A late or repeated packet does not move the last one back: the next
	// switch carries on from the newest sent.
	if !self.hasSent || int16(header.SequenceNumber-self.lastSequence) > 0 {
		self.lastSequence = header.SequenceNumber
	}
	if !self.hasSent || int32(header.Timestamp-self.lastTimestamp) > 0 {
		self.lastTimestamp = header.Timestamp
	}
	self.hasSent, self.lastSentAt = true, now
	return &rtp.Packet{Header: header, Payload: packet.Payload}, true
}

// isWholePictureStart says whether a packet of video begins a picture that
// needs none before it (a key frame), where a watcher can be switched to its
// layer. The codecs a device may send are VP8 and H.264 (see New).
func isWholePictureStart(mimeType string, payload []byte) bool {
	switch {
	case strings.EqualFold(mimeType, webrtc.MimeTypeVP8):
		return isVp8KeyFrameStart(payload)
	case strings.EqualFold(mimeType, webrtc.MimeTypeH264):
		return isH264KeyFrameStart(payload)
	}
	return false
}

// isVp8KeyFrameStart reads the VP8 payload descriptor (RFC 7741): the first
// packet of a frame has S set and partition 0, and the frame header after
// the descriptor has the inverse key frame bit clear.
func isVp8KeyFrameStart(payload []byte) bool {
	if len(payload) < 1 {
		return false
	}
	descriptor := payload[0]
	isStart := descriptor&0x10 != 0
	partition := descriptor & 0x07
	if !isStart || partition != 0 {
		return false
	}
	index := 1
	if descriptor&0x80 != 0 {
		if len(payload) <= index {
			return false
		}
		extension := payload[index]
		index++
		if extension&0x80 != 0 {
			if len(payload) <= index {
				return false
			}
			if payload[index]&0x80 != 0 {
				index += 2
			} else {
				index++
			}
		}
		if extension&0x40 != 0 {
			index++
		}
		if extension&0x30 != 0 {
			index++
		}
	}
	if len(payload) <= index {
		return false
	}
	return payload[index]&0x01 == 0
}

// H.264 NAL unit types (RFC 6184) that matter here.
const (
	h264TypeIdr           = 5
	h264TypeSps           = 7
	h264TypeAggregated    = 24
	h264TypeFragmentation = 28
)

// isH264KeyFrameStart says whether a packet starts an IDR picture: the
// sequence parameters before it, or the IDR slice itself, alone, in an
// aggregation packet, or as the first fragment.
func isH264KeyFrameStart(payload []byte) bool {
	if len(payload) < 1 {
		return false
	}
	switch payload[0] & 0x1f {
	case h264TypeIdr, h264TypeSps:
		return true
	case h264TypeAggregated:
		for index := 1; index+2 < len(payload); {
			size := int(payload[index])<<8 | int(payload[index+1])
			index += 2
			if index >= len(payload) {
				return false
			}
			switch payload[index] & 0x1f {
			case h264TypeIdr, h264TypeSps:
				return true
			}
			index += size
		}
	case h264TypeFragmentation:
		if len(payload) < 2 {
			return false
		}
		isFirst := payload[1]&0x80 != 0
		nalType := payload[1] & 0x1f
		return isFirst && (nalType == h264TypeIdr || nalType == h264TypeSps)
	}
	return false
}

// forwardVideo takes one layer of a person's camera: the first starts
// sending the camera to everybody else, and each is read until it ends.
func (self *room) forwardVideo(from *participant, remote *webrtc.TrackRemote) {
	layer := layerOf(remote)
	video, layerState, owed := self.addLayer(from, remote, layer)
	for _, other := range owed {
		go self.negotiate(other)
	}

	for {
		packet, _, err := remote.ReadRTP()
		if err != nil {
			break
		}
		video.send(layer, layerState, packet)
	}

	if self.removeLayer(video, layer, layerState) {
		self.unforwardVideo(video)
	}
}

// addLayer puts a layer on its camera, starting the camera when it is the first,
// and returns who is owed an offer for it.
func (self *room) addLayer(from *participant, remote *webrtc.TrackRemote, layer string) (*forwardedVideo, *videoLayer, []*participant) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	var video *forwardedVideo
	for _, each := range self.videos {
		if each.fromUserId == from.userId && each.publisher == from.connection {
			video = each
		}
	}
	var owed []*participant
	if video == nil {
		video = &forwardedVideo{
			fromUserId: from.userId, publisher: from.connection, codec: remote.Codec().RTPCodecCapability,
			layers: map[string]*videoLayer{}, watchers: map[string]*videoWatcher{},
		}
		self.videos = append(self.videos, video)
		for userId, other := range self.participants {
			if userId != from.userId && self.watch(other, video) {
				owed = append(owed, other)
			}
		}
	}
	layerState := &videoLayer{remote: remote}
	layerState.heardAtNanos.Store(time.Now().UnixNano())
	video.setLayer(layer, layerState)
	self.chooseLayers()
	return video, layerState, owed
}

// removeLayer takes an ended layer off its camera, and says whether the camera
// went with it.
func (self *room) removeLayer(video *forwardedVideo, layer string, layerState *videoLayer) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	// A camera whose last layer ended is taken out of the room at once, so
	// that a layer that starts meanwhile starts a camera of its own.
	isGone := video.dropLayer(layer, layerState)
	if isGone {
		self.removeVideo(video)
	} else {
		self.chooseLayers()
	}
	return isGone
}

// removeVideo takes a camera out of the list; the room's mutex is held.
func (self *room) removeVideo(video *forwardedVideo) {
	for index, each := range self.videos {
		if each == video {
			self.videos = append(self.videos[:index], self.videos[index+1:]...)
			break
		}
	}
}

// watch adds a way out for a camera to a person; the room's mutex is held.
// It says whether one was added, for an offer to the person.
func (self *room) watch(to *participant, video *forwardedVideo) bool {
	if video.watcherOf(to.userId) != nil {
		return false
	}
	local, err := webrtc.NewTrackLocalStaticRTP(video.codec, "video", video.fromUserId)
	if err != nil {
		log.Warningf("cannot send %q's camera to %q on call %q: %s", video.fromUserId, to.userId, self.callId, err)
		return false
	}
	sender, err := to.connection.AddTrack(local)
	if err != nil {
		log.Warningf("cannot send %q's camera to %q on call %q: %s", video.fromUserId, to.userId, self.callId, err)
		return false
	}
	watcher := &videoWatcher{userId: to.userId, local: local, sender: sender}
	video.addWatcher(watcher)
	// A picture the watcher's device lost is asked for again.
	go func() {
		defer deferutil.Recover()
		for {
			packets, _, err := sender.ReadRTCP()
			if err != nil {
				return
			}
			for _, packet := range packets {
				switch packet.(type) {
				case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
					video.askPictureFor(watcher)
				}
			}
		}
	}()
	return true
}

// unforwardVideo takes an ended camera away from everybody it went to.
func (self *room) unforwardVideo(video *forwardedVideo) {
	for _, other := range self.removeWatched(video) {
		go self.negotiate(other)
	}
}

// removeWatched removes a camera and its watchers, and returns who is owed an
// offer without it.
func (self *room) removeWatched(video *forwardedVideo) []*participant {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.removeVideo(video)
	var owed []*participant
	for userId, watcher := range video.takeWatchers() {
		other := self.participants[userId]
		if other == nil {
			continue
		}
		if err := other.connection.RemoveTrack(watcher.sender); err == nil {
			owed = append(owed, other)
		}
	}
	self.chooseLayers()
	return owed
}

// chooseLayers sets the layer of every camera each person is sent: whole
// for the person they feature, and for everybody while few cameras are on;
// the small copy otherwise. The room's mutex is held.
func (self *room) chooseLayers() {
	for _, watching := range self.participants {
		featured := self.featuredFor(watching)
		cameras := 0
		for _, video := range self.videos {
			if video.fromUserId != watching.userId {
				cameras++
			}
		}
		for _, video := range self.videos {
			watcher := video.watcherOf(watching.userId)
			if watcher == nil {
				continue
			}
			layer := layerSmall
			if cameras <= wholePicturesMost || video.fromUserId == featured {
				layer = layerWhole
			}
			video.want(watcher, layer)
		}
	}
}

// featuredFor is whose camera a person is sent whole: the one they chose,
// or else whoever is speaking, or spoke last before them when it is them.
// The room's mutex is held.
func (self *room) featuredFor(watching *participant) string {
	if watching.featuredUserId != "" {
		return watching.featuredUserId
	}
	if self.speakingUserId != "" && self.speakingUserId != watching.userId {
		return self.speakingUserId
	}
	if self.previousSpeakingUserId != watching.userId {
		return self.previousSpeakingUserId
	}
	return ""
}
