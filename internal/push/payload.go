package push

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/models"
)

// What a notification says, encrypted for the one phone it goes to.
//
// Neither Apple nor the relay may read a notification: what an alert says is
// somebody's mail. A phone makes a 256-bit key when it registers and gives it
// to its own server, which keeps it sealed. The server encrypts each
// notification's content with that key (AES-256-GCM, the nonce in front of
// the ciphertext and the tag behind it, which is CryptoKit's "combined" form
// on the phone), and the app's notification service extension decrypts it
// before iOS shows anything.

// PhoneKeyBytes is the length of a phone's payload key.
const PhoneKeyBytes = 32

// Content is a notification as the phone shows it, before encryption.
type Content struct {
	// NotificationKind is what this is: alert, herdr_question, coding_question,
	// goal_needs_you, speak_first, feed, approval, question, answer, circle, chat,
	// skill_share_call, photo, location, shopping, journalEveningQuestion or test.
	NotificationKind string `json:"notificationKind"`

	ConversationID string `json:"conversationId,omitempty"`
	RunID          string `json:"runId,omitempty"`
	CallID         string `json:"callId,omitempty"`

	// LocationUserID is, for a location notification, the person whose
	// arrival or departure it is, so that the app opens Location with them.
	LocationUserID string `json:"locationUserId,omitempty"`

	// For a shopping notification: the store to open the shopping screen at,
	// or the list somebody started shopping.
	ShoppingStoreName string `json:"shoppingStoreName,omitempty"`
	ShoppingListID    string `json:"shoppingListId,omitempty"`

	// JournalDay is, for the journal's evening question, the day it asks
	// about, written YYYY-MM-DD in the person's own calendar. The phone puts
	// five mood buttons on the notification and sets that day's mood from the
	// one pressed.
	JournalDay string `json:"journalDay,omitempty"`

	Title string `json:"title"`
	Body  string `json:"body"`

	// Buttons are what can be pressed on the notification itself.
	Buttons []Button `json:"buttons,omitempty"`

	// ThreadID groups notifications on the lock screen.
	ThreadID string `json:"threadId,omitempty"`

	// FeedItemID is, for a feed notification (notificationKind feed), the
	// card to open. A decision's choices are its buttons, as feed:<choice
	// key>, which the phone sends to ChooseAgentFeedItem.
	FeedItemID string `json:"feedItemId,omitempty"`

	// IsQuiet says the notification is shown without sound, for a brief that
	// is ready rather than something that cannot wait.
	IsQuiet bool `json:"isQuiet,omitempty"`

	// For a coding session's question: where to send the answer.
	Computer            string `json:"computer,omitempty"`
	PaneID              string `json:"paneId,omitempty"`
	QuestionFingerprint string `json:"questionFingerprint,omitempty"`

	// For a coding project's question (notificationKind coding_question): the
	// project to open, and the question in it.
	CodingProjectID  string `json:"codingProjectId,omitempty"`
	CodingQuestionID string `json:"codingQuestionId,omitempty"`

	// Wording, when set, writes the title and body in the language of the
	// person the phone belongs to (see PhoneLanguage), on the copy made for
	// that phone by ForLanguage. Title and Body are then what it leaves them
	// as. It is never sent.
	Wording func(content *Content, language string) `json:"-"`
}

// titleRunesMost and labelRunesMost are how much of a title or a button label
// a notification shows: one short line each.
const (
	titleRunesMost = 120
	labelRunesMost = 40
)

// Plain is a copy of the content whose Title, Body and button labels are
// plain text, with no Markdown mark in them. A title and a label are one
// line, cut short after they are converted, so a cut never lands inside
// syntax. The body keeps its line breaks.
func (self *Content) Plain() *Content {
	plain := *self
	plain.Title = plainLine(self.Title, titleRunesMost)
	plain.Body = models.PlainText(self.Body)
	if self.Buttons != nil {
		plain.Buttons = make([]Button, len(self.Buttons))
		for index, button := range self.Buttons {
			button.Label = plainLine(button.Label, labelRunesMost)
			plain.Buttons[index] = button
		}
	}
	return &plain
}

// plainLine is text as one plain line of at most runesMost characters.
func plainLine(text string, runesMost int) string {
	text = strings.Join(strings.Fields(models.PlainText(text)), " ")
	if runes := []rune(text); len(runes) > runesMost {
		return string(runes[:runesMost-1]) + "…"
	}
	return text
}

// Button is one action on a notification.
type Button struct {
	Label string `json:"label"`

	// ButtonAction is what pressing it does: approve, deny, answer:<option
	// number>, reply or open.
	ButtonAction string `json:"buttonAction"`
}

// Delivery is a notification as a server hands it to the relay: the content
// already encrypted for the phone, and the little Apple needs to route it.
// The relay writes everything Apple shows itself (relay.go), so a server
// holding a registration can make the phone show only an encrypted
// notification from the app, never words of its own.
type Delivery struct {
	// Sealed is the content, encrypted for the phone.
	Sealed string `json:"sealed"`

	// ThreadID groups notifications on the lock screen, and CollapseID makes
	// a newer notification replace an older one. Both are hashed with the
	// phone's key, so Apple and the relay never see a conversation or a
	// card's identifier.
	ThreadID   string `json:"threadId,omitempty"`
	CollapseID string `json:"collapseId,omitempty"`

	// ExpiresAt is when Apple gives up on a phone it cannot reach; zero is
	// deliveryLifetime from now.
	ExpiresAt time.Time `json:"expiresAt,omitzero"`

	// ActivityState is, for a Live Activity, the one word it shows: one of
	// activityStates. A Live Activity's delivery carries nothing else.
	ActivityState string `json:"activityState,omitempty"`

	// IsActivityEnded ends the Live Activity, showing ActivityState.
	IsActivityEnded bool `json:"isActivityEnded,omitempty"`

	// ActivityChangedAt is when the turn came to ActivityState, on the
	// server's clock. iOS shows the update with the latest aps.timestamp, so
	// it is what orders a turn's states; the relay's own clock would order
	// them by when each reached it.
	ActivityChangedAt time.Time `json:"activityChangedAt,omitzero"`
}

// activityStates are what a Live Activity may be told: the turn is working,
// waits for the person, is done, or failed.
var activityStates = map[string]bool{"working": true, "waiting": true, "done": true, "failed": true}

// activityDismissal is how long an ended Live Activity stays on the lock
// screen, so the person sees how it ended.
const activityDismissal = 15 * time.Minute

// activityChangedAtAgeMost and activityChangedAtSkewMost bound how far a
// server's ActivityChangedAt may be from the relay's clock before the relay
// uses its own instead: a server with a wrong clock, or one that writes a
// time in the future, must not put its updates ahead of every later one.
const (
	activityChangedAtAgeMost  = 5 * time.Minute
	activityChangedAtSkewMost = 30 * time.Second
)

// activityTimestamp is the aps.timestamp of a Live Activity's update: when
// the server says the state changed, when that is believable, and now
// otherwise.
func (self *Delivery) activityTimestamp(now time.Time) int64 {
	changedAt := self.ActivityChangedAt
	if changedAt.IsZero() || changedAt.Before(now.Add(-activityChangedAtAgeMost)) || changedAt.After(now.Add(activityChangedAtSkewMost)) {
		changedAt = now
	}
	return changedAt.Unix()
}

const (
	// deliveryLifetime is how long Apple keeps trying a phone that is off,
	// unless the server says otherwise: a card is still worth seeing an hour
	// later, and a newer one replaces it.
	deliveryLifetime = time.Hour

	// deliveryLifetimeMost is the longest a server may ask for.
	deliveryLifetimeMost = 24 * time.Hour

	// voipLifetime is how long Apple keeps trying to ring a phone that is
	// off, unless the server says otherwise, and voipLifetimeMost the longest
	// a server may ask for: a call that nobody picked up for minutes is over.
	voipLifetime     = 60 * time.Second
	voipLifetimeMost = 2 * time.Minute
)

// envelopeIdPattern is a thread or collapse identifier as EncryptContent
// makes one.
var envelopeIdPattern = regexp.MustCompile(`^[0-9a-f]{1,64}$`)

// sealedExpiry checks a delivery that carries sealed content, and says when
// Apple should give up on it: the delivery's own time, or lifetime from now,
// and never more than lifetimeMost from now.
func (self *Delivery) sealedExpiry(now time.Time, lifetime, lifetimeMost time.Duration) (time.Time, error) {
	if self.ActivityState != "" || self.IsActivityEnded || !self.ActivityChangedAt.IsZero() {
		return time.Time{}, fmt.Errorf("%w: a state is for a Live Activity, and this registration is the phone's", ErrRefused)
	}
	if self.Sealed == "" {
		return time.Time{}, fmt.Errorf("%w: the notification has no content", ErrRefused)
	}
	if _, err := base64.StdEncoding.Strict().DecodeString(self.Sealed); err != nil {
		return time.Time{}, fmt.Errorf("%w: the notification's content is not sealed", ErrRefused)
	}
	for _, identifier := range []string{self.ThreadID, self.CollapseID} {
		if identifier != "" && !envelopeIdPattern.MatchString(identifier) {
			return time.Time{}, fmt.Errorf("%w: a thread or collapse identifier is up to 64 hex digits", ErrRefused)
		}
	}
	expiresAt := self.ExpiresAt
	if expiresAt.IsZero() {
		expiresAt = now.Add(lifetime)
	}
	if expiresAt.Before(now) {
		return time.Time{}, fmt.Errorf("%w: the notification has expired", ErrRefused)
	}
	if expiresAt.After(now.Add(lifetimeMost)) {
		expiresAt = now.Add(lifetimeMost)
	}
	return expiresAt, nil
}

// notification is the delivery as Apple takes it, with the payload written
// here rather than by the server that asked.
func (self *Delivery) notification(now time.Time) (*Notification, error) {
	expiresAt, err := self.sealedExpiry(now, deliveryLifetime, deliveryLifetimeMost)
	if err != nil {
		return nil, err
	}
	payload, err := alertPayload(self.Sealed, self.ThreadID)
	if err != nil {
		return nil, err
	}
	if len(payload) > payloadBytesMost {
		return nil, ErrTooLarge
	}
	return &Notification{
		PushType: PushTypeAlert, Priority: 10, CollapseID: self.CollapseID, ExpiresAt: expiresAt, Payload: payload,
	}, nil
}

// voipNotification is the delivery as Apple takes it for a phone's VoIP
// token: only the sealed content. iOS hands a VoIP push to the app without
// showing anything, and the app decrypts the content with its own key and
// rings, so there is no "aps" dictionary to write. A ring is worth nothing
// once the call has been answered elsewhere or has given up, so it expires
// within voipLifetime unless the server asks for less, and never lasts more
// than voipLifetimeMost. It is never collapsed with another: two calls are
// two rings.
func (self *Delivery) voipNotification(now time.Time) (*Notification, error) {
	expiresAt, err := self.sealedExpiry(now, voipLifetime, voipLifetimeMost)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(map[string]string{"sealed": self.Sealed})
	if err != nil {
		return nil, err
	}
	if len(payload) > payloadBytesMost {
		return nil, ErrTooLarge
	}
	return &Notification{PushType: PushTypeVoIP, Priority: 10, ExpiresAt: expiresAt, Payload: payload}, nil
}

// fcmMessage is the delivery as Firebase takes it for an Android phone: data
// only, the sealed content and what the app needs before it has decrypted
// anything. There is nothing for the system to draw, so the app does, after
// decrypting; the relay and Google never see the words.
//
// A ring (the phone's voip registration) is a call-kind message of high
// priority that lives only voipLifetime, for the app to show a full-screen
// incoming call; it is never collapsed with another, as two calls are two
// rings. An ordinary alert is high priority too, since a chat message that
// waits for the phone to wake is late.
func (self *Delivery) fcmMessage(pushType string, now time.Time) (*FCMMessage, error) {
	if pushType == PushTypeLiveActivity {
		return self.turnFCMMessage(now)
	}
	lifetime, lifetimeMost, pushKind := deliveryLifetime, deliveryLifetimeMost, FCMPushKindNotification
	if pushType == PushTypeVoIP {
		lifetime, lifetimeMost, pushKind = voipLifetime, voipLifetimeMost, FCMPushKindCall
	}
	expiresAt, err := self.sealedExpiry(now, lifetime, lifetimeMost)
	if err != nil {
		return nil, err
	}
	message := &FCMMessage{
		Data:           map[string]string{FCMDataSealed: self.Sealed, FCMDataPushKind: pushKind},
		IsHighPriority: true,
		TimeToLive:     expiresAt.Sub(now),
	}
	if pushType != PushTypeVoIP {
		message.CollapseKey = self.CollapseID
		if self.ThreadID != "" {
			message.Data[FCMDataThreadID] = self.ThreadID
		}
	}
	if fcmDataBytes(message.Data) > payloadBytesMost {
		return nil, ErrTooLarge
	}
	return message, nil
}

// turnFCMMessage is the delivery as Firebase takes it for an Android phone's
// Live Activity registration: the one word of the turn's state, as a Live
// Activity is told, and nothing else. Only the newest state matters, so a
// state that has not been delivered yet is replaced by the next.
func (self *Delivery) turnFCMMessage(now time.Time) (*FCMMessage, error) {
	if self.Sealed != "" || self.ThreadID != "" || self.CollapseID != "" {
		return nil, fmt.Errorf("%w: a turn is told a state and nothing else", ErrRefused)
	}
	if !activityStates[self.ActivityState] {
		return nil, fmt.Errorf("%w: %q is not a state a turn shows", ErrRefused, self.ActivityState)
	}
	return &FCMMessage{
		Data: map[string]string{
			FCMDataPushKind:          FCMPushKindTurn,
			FCMDataActivityState:     self.ActivityState,
			FCMDataIsActivityEnded:   strconv.FormatBool(self.IsActivityEnded),
			FCMDataActivityChangedAt: strconv.FormatInt(self.activityTimestamp(now), 10),
		},
		IsHighPriority: true,
		CollapseKey:    "turn",
		TimeToLive:     deliveryLifetime,
	}, nil
}

// activityNotification is the delivery as Apple takes it for a Live
// Activity: written here from the state alone.
func (self *Delivery) activityNotification(now time.Time) (*Notification, error) {
	if self.Sealed != "" || self.ThreadID != "" || self.CollapseID != "" {
		return nil, fmt.Errorf("%w: a Live Activity is told a state and nothing else", ErrRefused)
	}
	if !activityStates[self.ActivityState] {
		return nil, fmt.Errorf("%w: %q is not a state a Live Activity shows", ErrRefused, self.ActivityState)
	}
	aps := map[string]any{
		"timestamp":     self.activityTimestamp(now),
		"event":         "update",
		"content-state": map[string]string{"activityState": self.ActivityState},
	}
	if self.IsActivityEnded {
		aps["event"] = "end"
		aps["dismissal-date"] = now.Add(activityDismissal).Unix()
	}
	payload, err := json.Marshal(map[string]any{"aps": aps})
	if err != nil {
		return nil, err
	}
	return &Notification{PushType: PushTypeLiveActivity, ExpiresAt: now.Add(deliveryLifetime), Payload: payload}, nil
}

// alertPayload is what Apple carries: in the open only "New message", in case
// the phone cannot decrypt, and the sealed content for the app's notification
// service extension to decrypt before iOS shows anything.
func alertPayload(sealed, threadId string) ([]byte, error) {
	aps := map[string]any{
		"alert":           map[string]string{"title": "TeaNode", "body": "New message"},
		"mutable-content": 1,
		"sound":           "default",
	}
	if threadId != "" {
		aps["thread-id"] = threadId
	}
	return json.Marshal(map[string]any{"aps": aps, "sealed": sealed})
}

// envelopeId hashes an identifier with the phone's key: the same for the
// same conversation on the same phone, meaningless to anybody else.
func envelopeId(key []byte, label, value string) string {
	if value == "" {
		return ""
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(label + "\x00" + value))
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

// EncryptContent seals content for the phone holding key, shortening the body
// when the payload the relay will make of it would be over what APNs takes.
//
// It is the one place every notification passes, after any Wording has
// rewritten it for a language, so it is where Title, Body and the button
// labels are made plain text (Content.Plain): a notification never shows a
// Markdown mark, whoever composed it.
func EncryptContent(key []byte, content *Content) (*Delivery, error) {
	if len(key) != PhoneKeyBytes {
		return nil, fmt.Errorf("push: a phone's key is %d bytes, not %d", len(key), PhoneKeyBytes)
	}
	content = content.Plain()
	threadId := envelopeId(key, "thread", content.ThreadID)
	collapseId := envelopeId(key, "card", content.CallID)
	// Base64 makes the ciphertext a third larger, and the "aps" dictionary
	// around it takes some. A body too long for what is left is cut to the
	// most characters that fit, found by halving, since a character is one
	// byte or four depending on the language.
	wrap := func(body string) (*Delivery, int, error) {
		withBody := *content
		withBody.Body = body
		plain, err := json.Marshal(&withBody)
		if err != nil {
			return nil, 0, err
		}
		sealed, err := seal(key, plain)
		if err != nil {
			return nil, 0, err
		}
		payload, err := alertPayload(sealed, threadId)
		if err != nil {
			return nil, 0, err
		}
		return &Delivery{Sealed: sealed, ThreadID: threadId, CollapseID: collapseId}, len(payload), nil
	}
	whole, size, err := wrap(content.Body)
	if err != nil || size <= payloadBytesMost {
		return whole, err
	}
	runes := []rune(content.Body)
	fitting, low, high := (*Delivery)(nil), 0, len(runes)
	for low < high {
		middle := (low + high + 1) / 2
		tried, size, err := wrap(string(runes[:middle]) + "…")
		if err != nil {
			return nil, err
		}
		if size <= payloadBytesMost {
			fitting, low = tried, middle
		} else {
			high = middle - 1
		}
	}
	if fitting == nil {
		return nil, ErrTooLarge
	}
	return fitting, nil
}

func seal(key, plain []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, nil)), nil
}

// DecryptContent reverses EncryptContent's sealing, for tests and for anybody
// checking what a phone will see.
func DecryptContent(key []byte, sealed string) (*Content, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < aead.NonceSize() {
		return nil, fmt.Errorf("push: the sealed content is too short")
	}
	plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], nil)
	if err != nil {
		return nil, err
	}
	var content Content
	return &content, json.Unmarshal(plain, &content)
}
