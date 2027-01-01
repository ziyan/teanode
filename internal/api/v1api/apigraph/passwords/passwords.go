package passwords

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/passwords"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/util/ratelimit"
	"github.com/ziyan/teanode/internal/util/secretbox"
)

// A person's Passwords: logins, cards and notes that only their own devices
// can read. The server stores sealed text and never opens it, so most of what
// is passed in and out here is a String holding the JSON a device made
// (internal/passwords describes it), and what the server checks is the shape
// around it: who may see what, which revision a change was based on, which
// recipients a share reaches.
//
// Whose items a call is about is decided in the database (the items a person
// owns, and those a share reaches for which a key sealed for their current
// public key is stored), so that a person who is not reached gets "not found"
// whatever the call.

// PasswordsQuery reads a person's Passwords.
type PasswordsQuery interface {
	// Whether the caller has set up Passwords, and what a device needs to
	// begin unlocking: the passphrase's salt and iteration count and the
	// public key. Needs passwords:use.
	ReadPasswordsSetup(ctx context.Context) (*PasswordsSetupView, error)

	// The caller's items, deleted ones too, and the items shared with them for
	// which a key sealed for their public key is stored. Items are returned
	// when their revision is above sinceRevision (all with none); itemIds are
	// every item the caller can open now, so that a device drops what is gone,
	// and a device that finds an identifier there that it does not hold asks
	// again from the start. Each answers all the person holds, so a document
	// may run it once, and a second one while the person's first is still
	// running (this or ListWaitingPasswordShares, for the same kind of
	// sign-in) is refused: try again. What is shared with the caller is
	// answered up to 64 MiB of sealed text, the keys stored first first. Needs
	// passwords:use.
	ListPasswordItems(ctx context.Context, arguments ListPasswordItemsArguments) (*PasswordItemListView, error)

	// The people a share reaches, to seal keys for: the person, if they are in
	// a circle with the caller, or the other members of a circle the caller is
	// in. Needs passwords:use.
	ListPasswordRecipients(ctx context.Context, arguments ListPasswordRecipientsArguments) ([]*PasswordRecipientView, error)

	// The people the caller's items reach who have set up Passwords and have
	// no key for an item yet: the caller's device seals those keys and sends
	// them with AddPasswordShareKeys. At most 2000 entries, the newest items
	// first; when more wait, every entry has hasMoreWaiting set. A person who
	// has too much shared with them already is left out (a key for them is not
	// stored), as the item's own list of recipients shows with hasTooMuchShared. Runs in the same place as ListPasswordItems
	// (one at a time for each person and kind of sign-in). Needs
	// passwords:use.
	ListWaitingPasswordShares(ctx context.Context) ([]*PasswordWaitingShareView, error)

	// The earlier versions the server kept of one of the caller's items, newest
	// first: the sealed fields and item key as they were, for the device to
	// open and show, and whether the person's own tap saved them. Only a
	// person's tap, since it hands out sealed content that a token has no
	// business reading. Needs passwords:use.
	ListPasswordItemVersions(ctx context.Context, arguments ListPasswordItemVersionsArguments) ([]*PasswordItemVersionView, error)

	// The public key of the server's own key, in base64 (65 bytes), which a
	// device seals an item key for when the person lets the agent use that
	// item. Made the first time it is asked for. Needs passwords:use.
	ReadPasswordsAgentKey(ctx context.Context) (string, error)
}

// PasswordsMutation changes a person's Passwords.
type PasswordsMutation interface {
	// Sets up Passwords with what a device made: the account key sealed by the
	// passphrase and by the recovery key, a proof hash of each, and the key
	// pair. Refused when already set up. Only a person's tap. Needs
	// passwords:use.
	SetUpPasswords(ctx context.Context, arguments SetUpPasswordsArguments) (*PasswordsSetupView, error)

	// Answers the sealed account key and private key for a proof of the
	// passphrase or, with isRecoveryKey, of the recovery key. Tries are
	// limited for each person, wrong ones are written to the audit log. Needs
	// passwords:use.
	UnlockPasswords(ctx context.Context, arguments UnlockPasswordsArguments) (*PasswordsUnlockView, error)

	// Replaces the passphrase, given a proof of the old passphrase or of the
	// recovery key. Only a person's tap. Needs passwords:use.
	ChangePasswordsPassphrase(ctx context.Context, arguments ChangePasswordsPassphraseArguments) (*PasswordsSetupView, error)

	// Replaces the recovery key, given a proof of the passphrase. Only a
	// person's tap. Needs passwords:use.
	ReplacePasswordsRecoveryKey(ctx context.Context, arguments ReplacePasswordsRecoveryKeyArguments) (*PasswordsSetupView, error)

	// How long a device stays unlocked, from 1 minute to 10080 (a week).
	// Making it longer than it is now needs a person's tap; making it shorter
	// does not. Needs passwords:use.
	UpdatePasswordsSettings(ctx context.Context, arguments UpdatePasswordsSettingsArguments) (*PasswordsSetupView, error)

	// Deletes the caller's setup, items, shares and keys, and the keys sealed
	// for them. This cannot be undone. Only a person's tap. Needs
	// passwords:use.
	ErasePasswords(ctx context.Context) (bool, error)

	// Saves one of the caller's items, new (no baseRevision) or changed
	// (baseRevision is the revision it was based on; another is refused). The
	// device makes the id, because the encryption names it. The kind cannot
	// change. Needs passwords:use.
	SavePasswordItem(ctx context.Context, arguments SavePasswordItemArguments) (*PasswordItemView, error)

	// Marks one of the caller's items deleted. It is kept 30 days, and its room
	// moves from the room for items to the allowance for deleted items and old
	// versions (a delete that is not a person's tap is refused when that is
	// full). Its recipients lose it and the agent's use of it ends, and the item
	// is marked needsNewKey if anybody held a copy of its key. Needs
	// passwords:use.
	DeletePasswordItem(ctx context.Context, arguments PasswordItemIDArguments) (*PasswordItemView, error)

	// Removes one of the caller's deleted items at once, with its old versions,
	// instead of after 30 days: how a person empties Recently deleted and frees
	// the allowance for deleted items. An item that is not deleted is refused.
	// Only a person's tap. Answers true. Needs passwords:use.
	PurgePasswordItem(ctx context.Context, arguments PasswordItemIDArguments) (bool, error)

	// Brings back an item that was deleted less than 30 days ago. Its
	// recipients wait for keys again, so only a person's tap does it. Needs
	// passwords:use.
	RestorePasswordItem(ctx context.Context, arguments PasswordItemIDArguments) (*PasswordItemView, error)

	// Puts an earlier version of one of the caller's items back (see
	// ListPasswordItemVersions): its fields and item key become the item's, the
	// content it replaces is kept as a version, the keys given to other people
	// and the agent's use are dropped (they were sealed from the key being
	// replaced), the item is marked needsNewKey and gets the next revision. The
	// device then gives it a new key at once with RekeyPasswordItem. baseRevision
	// is the revision the device read; another is refused as changed on another
	// device. Only a person's tap. Needs passwords:use.
	RestorePasswordItemVersion(ctx context.Context, arguments RestorePasswordItemVersionArguments) (*PasswordItemView, error)

	// Replaces who an item is shared with, and stores the keys the caller's
	// device sealed for the recipients. A tap is needed when this adds a
	// person or a circle (decided once the item is locked, so a call waiting
	// behind another is judged on what that one left). Each key's recipient
	// must be reached by a grantee and the key must be sealed for their
	// current public key, and each key names, in itemKey, the item key the
	// device opened to seal it (required when keys are given) and is refused as
	// changed on another device when that is no longer the item's. A key
	// already stored is replaced only by a tap, and only if a token stored it.
	// A person the caller shares no circle with, or a circle the caller is not
	// in, is not found. A change that would take the caller's items past 50000
	// pairs of an item and a person they reach is refused (one that does not
	// add to the number is not). A key for a recipient who already has 64 MiB of
	// sealed text shared with them is not stored: the recipient shows
	// hasTooMuchShared and the call goes ahead for the others. Needs
	// passwords:use.
	SetPasswordItemShares(ctx context.Context, arguments SetPasswordItemSharesArguments) (*PasswordItemView, error)

	// Stores keys sealed for recipients the caller's items already reach, such
	// as the waiting ones. Each key names, in itemKey, the item key the device
	// opened to seal it, and is refused as changed on another device when that
	// is no longer the item's. A key already stored is left as it is by a call
	// that is not a tap; a tap replaces one a token stored; only a re-key
	// replaces one a tap stored. It widens nothing, so it needs no tap. Counts
	// one write for each item named. Answers how many keys it stored. Needs
	// passwords:use.
	AddPasswordShareKeys(ctx context.Context, arguments AddPasswordShareKeysArguments) (int, error)

	// Lets the agent use one of the caller's items, with the item key sealed
	// for the server's agent key (ReadPasswordsAgentKey), or stops it. A card
	// cannot be used by the agent. Turning it on needs a person's tap; turning
	// it off does not. Needs passwords:use.
	SetPasswordItemUsableByAgent(ctx context.Context, arguments SetPasswordItemUsableByAgentArguments) (*PasswordItemView, error)

	// Gives an item a new item key when access to it narrows (somebody removed
	// from its shares, or the agent no longer allowed to use it), so that a
	// copy of the old sealed key opens nothing that is saved from now on. The
	// device sends the fields sealed under the new key and the new key sealed
	// for the account key, for each recipient who keeps access and, if the
	// agent still uses the item, for the agent key. Every key stored for a
	// recipient is replaced by the ones given; a recipient the item reaches
	// and is given none waits. It never widens access, so it needs no tap, and
	// it can end the agent's use of an item (a null itemKeyByAgentKey) but
	// never begin it. It clears the item's needsNewKey, and works on a deleted
	// item too, so that a restore can follow. Needs passwords:use.
	RekeyPasswordItem(ctx context.Context, arguments RekeyPasswordItemArguments) (*PasswordItemView, error)
}

// PasswordsSetupView is whether the caller has set up Passwords and what a
// device needs to begin unlocking.
type PasswordsSetupView struct {
	IsSetUp bool `json:"isSetUp"`

	// PassphraseSalt (base64) and PassphraseIterationCount make the key the
	// passphrase makes. Null until set up.
	PassphraseSalt           *string `json:"passphraseSalt"`
	PassphraseIterationCount *int    `json:"passphraseIterationCount"`

	// PublicKey is the person's public key, base64 of 65 bytes. Null until set
	// up.
	PublicKey *string `json:"publicKey"`

	// LockAfterMinutes is how long a device stays unlocked.
	LockAfterMinutes int `json:"lockAfterMinutes"`

	// ItemCount is how many items the caller has that are not deleted.
	ItemCount int `json:"itemCount"`
}

// PasswordsUnlockView is what a proof opens: the account key sealed by the
// secret the proof was of, the private key sealed by the account key, and the
// public key.
type PasswordsUnlockView struct {
	AccountKeyWrapped      string `json:"accountKeyWrapped"`
	PrivateKeyByAccountKey string `json:"privateKeyByAccountKey"`
	PublicKey              string `json:"publicKey"`
}

// PasswordItemView is one item, sealed. ItemKey is the item key sealed for the
// reader: by the account key for the owner, by their key pair for a person it
// is shared with.
type PasswordItemView struct {
	ID          string `json:"id"`
	OwnerUserID string `json:"ownerUserId"`
	OwnerName   string `json:"ownerName"`

	// OwnerPublicKey is the owner's current public key (base64 of 65 bytes).
	// A recipient opens ItemKey with it (the owner's key is mixed into the
	// sealing, so a key the server planted does not open) after checking that
	// it is the key their device knows for that person.
	OwnerPublicKey string `json:"ownerPublicKey"`

	// ItemKind is login, card or note.
	ItemKind        string `json:"itemKind"`
	EncryptedFields string `json:"encryptedFields"`
	ItemKey         string `json:"itemKey"`

	IsSharedWithMe bool  `json:"isSharedWithMe"`
	Revision       int64 `json:"revision"`

	IsUsableByAgent   bool       `json:"isUsableByAgent"`
	LastUsedByAgentAt *time.Time `json:"lastUsedByAgentAt"`

	// NeedsNewKey is set when access to the item narrowed (somebody removed,
	// the agent's use ended, the item deleted while shared) so that a copy of
	// its old key may still be held. The owner's device clears it with
	// RekeyPasswordItem. Always false for an item shared with the reader.
	NeedsNewKey bool `json:"needsNewKey"`

	// DeletedAt is set on a deleted item, which only its owner lists.
	DeletedAt *time.Time `json:"deletedAt"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`

	// Shares are who the item is shared with: the owner's, empty for anybody
	// else.
	Shares []*PasswordShareView `json:"shares"`
}

// PasswordShareView is one grantee of an item.
type PasswordShareView struct {
	ID string `json:"id"`

	// The person or the circle, never both.
	GranteeUserID   *string `json:"granteeUserId"`
	GranteeCircleID *string `json:"granteeCircleId"`
	GranteeName     string  `json:"granteeName"`

	// Recipients are everyone the share reaches.
	Recipients []*PasswordRecipientView `json:"recipients"`
}

// PasswordRecipientView is a person an item can be sealed for.
type PasswordRecipientView struct {
	UserID   string `json:"userId"`
	Name     string `json:"name"`
	Username string `json:"username"`

	// PublicKey is null for a person who has not set up Passwords.
	PublicKey *string `json:"publicKey"`

	// HasKey is whether a key sealed for this item and their current public
	// key is stored; always false where no item is in question.
	HasKey bool `json:"hasKey"`

	// HasTooMuchShared is true when storing a key for this item would take the
	// person past what others may share with them (64 MiB of sealed text and
	// 20,000 items in all, 8 MiB and 5,000 items from any one owner), so none is
	// stored. Only for a person without a key, where an item is in question.
	HasTooMuchShared bool `json:"hasTooMuchShared"`
}

// PasswordItemVersionView is one earlier version of an item the caller owns,
// sealed. VersionID names it among the item's versions for
// RestorePasswordItemVersion. SavedAt is when a later save replaced it, which
// is the day it stopped being the item.
type PasswordItemVersionView struct {
	VersionID string    `json:"versionId"`
	SavedAt   time.Time `json:"savedAt"`

	// IsSavedByPerson is true when the person's own tap on a screen saved this
	// content, false when a program holding a token did.
	IsSavedByPerson bool `json:"isSavedByPerson"`

	// EncryptedFields and ItemKey are the item's then: the fields sealed by the
	// item key, and the item key sealed by the account key.
	EncryptedFields string `json:"encryptedFields"`
	ItemKey         string `json:"itemKey"`

	// ItemKind is login, card or note, which a version never changes.
	ItemKind string `json:"itemKind"`
}

// PasswordItemListView is the answer to a device's question of what changed.
type PasswordItemListView struct {
	Items   []*PasswordItemView `json:"items"`
	ItemIDs []string            `json:"itemIds"`

	// Revision is the highest revision visible to the caller; 0 with none.
	Revision int64 `json:"revision"`
}

// PasswordWaitingShareView is a recipient an item still needs a key for.
type PasswordWaitingShareView struct {
	ItemID    string                 `json:"itemId"`
	Recipient *PasswordRecipientView `json:"recipient"`

	// HasMoreWaiting is true on every entry when more wait than the 2000
	// listed, which are those of the newest items.
	HasMoreWaiting bool `json:"hasMoreWaiting"`
}

type ListPasswordItemsArguments struct {
	// SinceRevision is the highest revision the device has; leave out for all.
	SinceRevision *int64 `json:"sinceRevision" graphapi:"nullable"`
}

type ListPasswordRecipientsArguments struct {
	// GranteeUserID is a person in a circle with the caller; leave out when
	// asking about a circle.
	GranteeUserID string `json:"granteeUserId" graphapi:"nullable"`

	// GranteeCircleID is a circle the caller is in; leave out when asking
	// about a person.
	GranteeCircleID string `json:"granteeCircleId" graphapi:"nullable"`
}

// PasswordsSetup is what a device made when the person set up Passwords
// (PasswordsSetupInput in the schema). Every sealed value is the JSON text
// of the format internal/passwords describes.
type PasswordsSetup struct {
	AccountKeyByPassphrase   string `json:"accountKeyByPassphrase"`
	PassphraseSalt           string `json:"passphraseSalt"`
	PassphraseIterationCount int    `json:"passphraseIterationCount"`
	PassphraseProofHash      string `json:"passphraseProofHash"`
	AccountKeyByRecoveryKey  string `json:"accountKeyByRecoveryKey"`
	RecoveryKeyProofHash     string `json:"recoveryKeyProofHash"`
	PublicKey                string `json:"publicKey"`
	PrivateKeyByAccountKey   string `json:"privateKeyByAccountKey"`
}

type SetUpPasswordsArguments struct {
	Input PasswordsSetup `json:"input"`
}

type UnlockPasswordsArguments struct {
	// Proof is the proof of the passphrase, or of the recovery key, in base64.
	Proof string `json:"proof"`

	// IsRecoveryKey says the proof is of the recovery key.
	IsRecoveryKey *bool `json:"isRecoveryKey" graphapi:"nullable"`
}

// PasswordsPassphraseChange is a new passphrase, with a proof of the old one
// or of the recovery key (PasswordsPassphraseChangeInput in the schema).
type PasswordsPassphraseChange struct {
	Proof                    string `json:"proof"`
	IsRecoveryKey            *bool  `json:"isRecoveryKey" graphapi:"nullable"`
	AccountKeyByPassphrase   string `json:"accountKeyByPassphrase"`
	PassphraseSalt           string `json:"passphraseSalt"`
	PassphraseIterationCount int    `json:"passphraseIterationCount"`
	PassphraseProofHash      string `json:"passphraseProofHash"`
}

type ChangePasswordsPassphraseArguments struct {
	Input PasswordsPassphraseChange `json:"input"`
}

// PasswordsRecoveryKeyReplacement is a new recovery key, with a proof of the
// passphrase (PasswordsRecoveryKeyReplacementInput in the schema).
type PasswordsRecoveryKeyReplacement struct {
	Proof                   string `json:"proof"`
	AccountKeyByRecoveryKey string `json:"accountKeyByRecoveryKey"`
	RecoveryKeyProofHash    string `json:"recoveryKeyProofHash"`
}

type ReplacePasswordsRecoveryKeyArguments struct {
	Input PasswordsRecoveryKeyReplacement `json:"input"`
}

type UpdatePasswordsSettingsArguments struct {
	LockAfterMinutes int `json:"lockAfterMinutes"`
}

// PasswordItem is one item a device saves (PasswordItemInput in the schema).
type PasswordItem struct {
	// ID is made by the device: a lower case UUID.
	ID              string `json:"id"`
	ItemKind        string `json:"itemKind"`
	EncryptedFields string `json:"encryptedFields"`
	ItemKey         string `json:"itemKey"`

	// BaseRevision is the revision the change is based on; null for a new
	// item.
	BaseRevision *int64 `json:"baseRevision" graphapi:"nullable"`
}

type SavePasswordItemArguments struct {
	Input PasswordItem `json:"input"`
}

type PasswordItemIDArguments struct {
	ID string `json:"id"`
}

type ListPasswordItemVersionsArguments struct {
	ItemID string `json:"itemId"`
}

type RestorePasswordItemVersionArguments struct {
	ItemID string `json:"itemId"`

	// VersionID is the versionId ListPasswordItemVersions gave.
	VersionID string `json:"versionId"`

	// BaseRevision is the revision the device read the item at.
	BaseRevision int64 `json:"baseRevision"`
}

// PasswordShareGrantee is who an item is shared with: a person or a circle,
// not both (PasswordShareGranteeInput in the schema).
type PasswordShareGrantee struct {
	GranteeUserID   string `json:"granteeUserId" graphapi:"nullable"`
	GranteeCircleID string `json:"granteeCircleId" graphapi:"nullable"`
}

// PasswordShareKey is an item key sealed for one recipient
// (PasswordShareKeyInput in the schema).
type PasswordShareKey struct {
	RecipientUserID       string `json:"recipientUserId"`
	ItemKeyByRecipientKey string `json:"itemKeyByRecipientKey"`

	// RecipientPublicKey is the public key it was sealed for.
	RecipientPublicKey string `json:"recipientPublicKey"`

	// ItemKey is the item key, sealed by the account key as the item view shows
	// it, that the device opened to seal this key. Required whenever keys are
	// given: a key whose ItemKey is no longer the item's is refused as changed
	// on another device.
	ItemKey *string `json:"itemKey" graphapi:"nullable"`
}

// PasswordItemShares is the new set of grantees of an item with the keys for
// the recipients (PasswordItemSharesInput in the schema).
type PasswordItemShares struct {
	ItemID   string                 `json:"itemId"`
	Grantees []PasswordShareGrantee `json:"grantees"`
	Keys     []PasswordShareKey     `json:"keys" graphapi:"nullable"`
}

type SetPasswordItemSharesArguments struct {
	Input PasswordItemShares `json:"input"`
}

// PasswordItemShareKey is an item key sealed for one recipient of one item
// (PasswordItemShareKeyInput in the schema).
type PasswordItemShareKey struct {
	ItemID                string `json:"itemId"`
	RecipientUserID       string `json:"recipientUserId"`
	ItemKeyByRecipientKey string `json:"itemKeyByRecipientKey"`
	RecipientPublicKey    string `json:"recipientPublicKey"`

	// ItemKey is the item key, sealed by the account key as the item view
	// shows it, that the device opened to seal this key. AddPasswordShareKeys
	// requires it and refuses a key whose ItemKey is no longer the item's;
	// RekeyPasswordItem's share keys leave it out, because they are sealed from
	// the new key in the same call.
	ItemKey *string `json:"itemKey" graphapi:"nullable"`
}

type AddPasswordShareKeysArguments struct {
	Keys []PasswordItemShareKey `json:"keys"`
}

// PasswordItemAgentUse turns the agent's use of an item on or off
// (PasswordItemAgentUseInput in the schema).
type PasswordItemAgentUse struct {
	ItemID          string `json:"itemId"`
	IsUsableByAgent bool   `json:"isUsableByAgent"`

	// ItemKeyByAgentKey is the item key sealed for the server's agent key;
	// needed when turning it on.
	ItemKeyByAgentKey *string `json:"itemKeyByAgentKey" graphapi:"nullable"`
}

type SetPasswordItemUsableByAgentArguments struct {
	Input PasswordItemAgentUse `json:"input"`
}

// PasswordItemRekey is an item sealed again under a new item key
// (PasswordItemRekeyInput in the schema).
type PasswordItemRekey struct {
	ID string `json:"id"`

	// BaseRevision is the revision the device read the item at.
	BaseRevision int64 `json:"baseRevision"`

	// EncryptedFields are the same fields, sealed with the new item key.
	EncryptedFields string `json:"encryptedFields"`

	// ItemKey is the new item key, sealed with the account key.
	ItemKey string `json:"itemKey"`

	// ShareKeys are the new item key sealed for each recipient who keeps access.
	ShareKeys []PasswordItemShareKey `json:"shareKeys"`

	// ItemKeyByAgentKey is the new item key sealed for the agent key; null ends
	// the agent's use of the item, and it must be null for an item the agent
	// does not use.
	ItemKeyByAgentKey *string `json:"itemKeyByAgentKey" graphapi:"nullable"`
}

type RekeyPasswordItemArguments struct {
	Input PasswordItemRekey `json:"input"`
}

const (
	// passwordsFieldsMostBytes bounds a sealed item: a note of a few
	// thousand words, or a login with several passkeys, fits well within it.
	passwordsFieldsMostBytes = 512 * 1024

	// passwordsKeyMostBytes bounds any other sealed value, which holds a key.
	passwordsKeyMostBytes = 8 * 1024

	// passwordsSealedKeyCiphertextBytes is the ciphertext of a 32 byte item
	// key sealed for a key pair: the 32 bytes and the 16 byte tag.
	passwordsSealedKeyCiphertextBytes = passwords.KeyLength + 16

	// passwordsSealedKeyMostBytes bounds the text of an item key sealed for a
	// key pair. Written in its one canonical form it is 232 bytes; this leaves
	// room and no more.
	passwordsSealedKeyMostBytes = 400

	passwordShareGranteesMost = 100
	passwordShareKeysMost     = 1000

	// passwordUnlockFailuresBurst is how many wrong proofs one person may give
	// in a row; passwordUnlockFailuresPerHour is how fast that is given back.
	passwordUnlockFailuresBurst   = 10
	passwordUnlockFailuresPerHour = 30

	// passwordWritesPerHour is how fast a person's writes to Passwords are
	// given back. A CSV import of a few thousand items must still fit in the
	// burst.
	passwordWritesPerHour = 5000
)

// passwordWritesBurst is how many writes to Passwords (saves, re-keys, deletes,
// restores, shares and share keys, and letting the agent use an item) one
// person may make in a row. It is a variable so that a test can lower it.
var passwordWritesBurst int64 = 5000

// passwordsOnATap is what a call is told when only a person's own tap may make
// it. It begins with api.TapRequiredPhrase, which the command line recognizes.
const passwordsOnATap = api.TapRequiredPhrase + ": setting up, erasing and changing the secrets of Passwords, sharing an item with someone new, letting the agent use an item, reading or putting back an earlier version of an item, and making a device stay unlocked for longer are done on the Passwords page of the dashboard or in the TeaNode phone app, not from a command line or an API token"

// The sentences a person is told, which the clients show as they are.
const (
	passwordsWrongPassphraseSentence  = "That passphrase is not right."
	passwordsWrongRecoveryKeySentence = "That recovery key is not right."
	passwordsItemChangedSentence      = "This item changed on another device. Open it again."
	passwordsKeyChangedSentence       = "That person's key changed since it was read. Read their key again and seal the item for it."
	passwordsCardSentence             = "A card cannot be used by the agent."
	passwordsFullSentence             = "Passwords is full: delete items or make notes shorter."
	passwordsKeptFullSentence         = "Passwords is keeping too many deleted items and old versions: a person empties Recently deleted on the Passwords page."
	passwordsTooManyWritesSentence    = "Too many changes to Passwords in a short time. Try again in a few minutes."
	passwordsListRunningSentence      = "Passwords is already being read for you. Try again in a moment."
	passwordsBusySentence             = "Passwords is busy with other changes. Try again in a moment."
	passwordsSharesFullSentence       = "Your items are shared with too many people. Share fewer items, or with fewer people."
	passwordsAlreadySetUpSentence     = "Passwords is already set up."
	passwordsNotSetUpSentence         = "Passwords is not set up yet."
)

var passwordItemIdPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// requirePasswordsPerson is the caller, if they may keep Passwords. The
// console is not a person and has none.
func (self *PasswordsResolver) requirePasswordsPerson(ctx context.Context) (*api.Principal, error) {
	principal, err := graphaccess.RequirePermission(ctx, models.PermissionPasswordsUse)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotFound
	}
	return principal, nil
}

// requirePasswordsTap refuses a call that is not a person's own tap.
func requirePasswordsTap(principal *api.Principal) error {
	if !principal.IsPersonsTap() {
		return fmt.Errorf("%w: %s", api.ErrPermissionDenied, passwordsOnATap)
	}
	return nil
}

// PasswordsFailure is an error from the database as the API reports it: the
// refusals Passwords makes keep the words that say what to do.
func PasswordsFailure(err error) error {
	switch {
	case errors.Is(err, db.ErrPasswordRevisionStale):
		return fmt.Errorf("%w: %s", api.ErrConflict, passwordsItemChangedSentence)
	case errors.Is(err, db.ErrPasswordKeyStale):
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, passwordsKeyChangedSentence)
	case errors.Is(err, db.ErrPasswordCardNotUsableByAgent):
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, passwordsCardSentence)
	case errors.Is(err, db.ErrPasswordsFull):
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, passwordsFullSentence)
	case errors.Is(err, db.ErrPasswordsKeptFull):
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, passwordsKeptFullSentence)
	case errors.Is(err, db.ErrPasswordRecipientFull):
		// The error is the sentence itself, naming the person.
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, errorprefix.ForPerson(err))
	case errors.Is(err, db.ErrPasswordSharesFull):
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, passwordsSharesFullSentence)
	case errors.Is(err, db.ErrPasswordsBusy), isLockTimeout(err):
		return fmt.Errorf("%w: %s", api.ErrTooManyRequests, passwordsBusySentence)
	case errors.Is(err, db.ErrPasswordTapRequired):
		return fmt.Errorf("%w: %s", api.ErrPermissionDenied, passwordsOnATap)
	case errors.Is(err, db.ErrAlreadyExists):
		return fmt.Errorf("%w: %s", api.ErrAlreadyExists, passwordsAlreadySetUpSentence)
	}
	return graphaccess.ArgumentFailure(err)
}

// isLockTimeout says the database gave up waiting for a lock (SQLSTATE 55P03,
// lock_not_available), which every change of Passwords does after
// passwordsLockTimeout in the db package. The locks it takes first are mapped to
// db.ErrPasswordsBusy there; a row lock taken after them can time out the same
// way, and is the same answer.
func isLockTimeout(err error) bool {
	var failure *pgconn.PgError
	return errors.As(err, &failure) && failure.Code == "55P03"
}

// passwordsLimiters are the limits on one person's use of Passwords that are
// kept in memory for this instance, as the abuse limits elsewhere are. Each is
// a bucket for each person and kind of credential (passwordsLimitKey), so that
// what a program holding a stolen token does cannot use up what the person's
// own taps on a screen may do.
//
// The limit on wrong proofs is not here: it guards the passphrase, so it is
// counted in the database by every instance together (checkPasswordsProof).
type passwordsLimiters struct {
	once sync.Once

	// writes holds the writes made.
	writes *ratelimit.Registry

	// listing holds the people (by passwordsLimitKey) whose listing is
	// running now, with when it began.
	listing      map[string]time.Time
	listingMutex sync.Mutex
}

func (self *PasswordsResolver) passwordsLimiters() *passwordsLimiters {
	self.passwordsLimits.once.Do(func() {
		self.passwordsLimits.writes = ratelimit.NewRegistry(
			passwordWritesPerHour/3600.0, passwordWritesBurst, 20000, time.Hour)
	})
	return &self.passwordsLimits
}

// passwordsListStaleAfter is how long a listing counts as running. A listing
// is released when its answer has been written (which has its own deadline of
// passwordsListWriteTimeout), so this only matters for one that never was.
const passwordsListStaleAfter = 3 * time.Minute

// takePasswordsListing lets one listing (ListPasswordItems or
// ListWaitingPasswordShares) for a person run at a time: each answers up to
// everything the person holds, and several at once multiply the memory the
// server needs. A second one is turned away to try again. The place is the
// write and unlock limiters' (passwordsLimitKey): one for the person's own
// taps and one for every other way in, so that a program holding a token that
// reads slowly cannot keep the person's own dashboard from listing. The
// function it answers gives the place back; the place is held until the answer
// has been written, not only until the resolver returns, because the answer
// stays in memory while a slow reader takes it.
func (self *PasswordsResolver) takePasswordsListing(principal *api.Principal) (func(), error) {
	limitKey := passwordsLimitKey(principal)
	limiters := self.passwordsLimiters()
	limiters.listingMutex.Lock()
	defer limiters.listingMutex.Unlock()
	if limiters.listing == nil {
		limiters.listing = map[string]time.Time{}
	}
	if beganAt, isRunning := limiters.listing[limitKey]; isRunning && time.Since(beganAt) < passwordsListStaleAfter {
		return nil, fmt.Errorf("%w: %s", api.ErrTooManyRequests, passwordsListRunningSentence)
	}
	began := time.Now()
	limiters.listing[limitKey] = began
	return func() {
		limiters.listingMutex.Lock()
		defer limiters.listingMutex.Unlock()
		if limiters.listing[limitKey].Equal(began) {
			delete(limiters.listing, limitKey)
		}
	}, nil
}

// passwordsLimitKey is the bucket a call is counted in: one for the person's
// own taps (the dashboard and the phone app) and one for every other way in,
// a command line token, the extension, an OAuth grant or an operator signed in
// as the person.
func passwordsLimitKey(principal *api.Principal) string {
	if principal.IsPersonsTap() {
		return principal.User.ID + ":tap"
	}
	return principal.User.ID + ":other"
}

// takePasswordsWrite counts one write to Passwords, and refuses it when the
// person has made too many. The check comes before the call is looked at, so
// that refused calls count too: each one costs the server a transaction.
//
// A call that changes several items counts one write for each item it names
// (itemCount), not one for the call, so that naming a thousand items in one
// call costs what a thousand calls do.
func (self *PasswordsResolver) takePasswordsWrite(principal *api.Principal, itemCount int) error {
	if itemCount < 1 {
		itemCount = 1
	}
	bucket := self.passwordsLimiters().writes.For(passwordsLimitKey(principal))
	taken := bucket.TakeAvailable(int64(itemCount))
	if taken < int64(itemCount) {
		bucket.Give(taken)
		return fmt.Errorf("%w: %s", api.ErrTooManyRequests, passwordsTooManyWritesSentence)
	}
	return nil
}

// isSealedText reports whether a value is a sealed value of the format in
// internal/passwords, within a size: version 1, a 12 byte nonce, a ciphertext
// that holds at least the 16 byte tag, all in canonical base64.
func isSealedText(text string, mostBytes int) bool {
	if len(text) > mostBytes {
		return false
	}
	_, err := passwords.ParseSealed(text)
	return err == nil
}

// isSealedKeyForKeyPairText reports whether a value is an item key sealed for a
// key pair (a recipient's, or the server's agent key) and nothing else: the
// shape of any value sealed for a key pair (version 1, a 12 byte nonce, an
// ephemeral public key of 65 bytes starting with 04) with a ciphertext of
// exactly the sealed size of a 32 byte key, the 32 bytes and the 16 byte tag,
// written the one way every client writes it: no white space, the fields in
// the order version, ephemeralPublicKey, nonce, ciphertext, at most
// passwordsSealedKeyMostBytes. The server cannot open it, so this is what
// stops a program holding a token from storing kilobytes of garbage as a "key"
// that every recipient's list then carries, and from padding a key with white
// space so that it is longer than the row it replaces and the bounds on what
// is shared with a person no longer hold.
func isSealedKeyForKeyPairText(text string) bool {
	if len(text) > passwordsSealedKeyMostBytes {
		return false
	}
	sealed, err := passwords.ParseSealedForKeyPair(text)
	return err == nil && len(sealed.Ciphertext) == passwordsSealedKeyCiphertextBytes && sealed.String() == text
}

// isProofHashText reports whether a value is base64 of a SHA-256 hash.
func isProofHashText(text string) bool {
	decoded, err := passwords.DecodeCanonicalBase64(text)
	return err == nil && len(decoded) == 32
}

// isPasswordsPublicKey reports whether a value is base64 of a point on the P-256
// curve in its 65 byte form, which is what every key sealed for it assumes.
func isPasswordsPublicKey(text string) bool {
	decoded, err := passwords.DecodeCanonicalBase64(text)
	return err == nil && passwords.CheckPublicKey(decoded) == nil
}

func isPasswordsSalt(text string) bool {
	decoded, err := passwords.DecodeCanonicalBase64(text)
	return err == nil && len(decoded) >= 8 && len(decoded) <= 64
}

func passwordsInvalid(format string, arguments ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{api.ErrInvalidArguments}, arguments...)...)
}

func describePasswordRecipient(recipient *models.PasswordRecipient) *PasswordRecipientView {
	view := &PasswordRecipientView{
		UserID: recipient.UserID, Name: recipient.Name, Username: recipient.Username, HasKey: recipient.HasKey,
		HasTooMuchShared: recipient.HasTooMuchShared,
	}
	if recipient.PublicKey != "" {
		view.PublicKey = &recipient.PublicKey
	}
	return view
}

func describePasswordRecipients(recipients []*models.PasswordRecipient) []*PasswordRecipientView {
	views := make([]*PasswordRecipientView, 0, len(recipients))
	for _, recipient := range recipients {
		views = append(views, describePasswordRecipient(recipient))
	}
	return views
}

func describePasswordItem(item *models.PasswordItem) *PasswordItemView {
	view := &PasswordItemView{
		ID: item.ID, OwnerUserID: item.OwnerUserID, OwnerName: item.OwnerName, OwnerPublicKey: item.OwnerPublicKey, ItemKind: string(item.ItemKind),
		EncryptedFields: item.EncryptedFields, ItemKey: item.ItemKeyByAccountKey, IsSharedWithMe: item.IsSharedWithMe,
		Revision: item.Revision, IsUsableByAgent: item.IsUsableByAgent, LastUsedByAgentAt: item.LastUsedByAgentAt,
		DeletedAt: item.DeletedAt, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
		Shares: []*PasswordShareView{},
	}
	if item.IsSharedWithMe {
		view.ItemKey = item.ItemKeyByRecipientKey
		return view
	}
	view.NeedsNewKey = item.NeedsNewKey
	for _, share := range item.Shares {
		shareView := &PasswordShareView{ID: share.ID, GranteeName: share.GranteeName, Recipients: describePasswordRecipients(share.Recipients)}
		if share.GranteeUserID != "" {
			shareView.GranteeUserID = &share.GranteeUserID
		}
		if share.GranteeCircleID != "" {
			shareView.GranteeCircleID = &share.GranteeCircleID
		}
		view.Shares = append(view.Shares, shareView)
	}
	return view
}

func (self *PasswordsResolver) describePasswordsSetup(tx db.Transaction, userId string) (*PasswordsSetupView, error) {
	setup, err := tx.GetPasswordsSetup(userId)
	if err != nil {
		return nil, err
	}
	itemCount, err := tx.CountPasswordItems(userId)
	if err != nil {
		return nil, err
	}
	view := &PasswordsSetupView{LockAfterMinutes: models.PasswordsLockAfterMinutesDefault, ItemCount: itemCount}
	if setup != nil {
		view.IsSetUp, view.LockAfterMinutes = true, setup.LockAfterMinutes
		view.PassphraseSalt, view.PassphraseIterationCount, view.PublicKey = &setup.PassphraseSalt, &setup.PassphraseIterationCount, &setup.PublicKey
	}
	return view, nil
}

// requirePasswordsSetUp refuses a call that needs a setup when the caller has
// none.
func requirePasswordsSetUp(tx db.Transaction, userId string) (*models.PasswordSetup, error) {
	setup, err := tx.GetPasswordsSetup(userId)
	if err != nil {
		return nil, err
	}
	if setup == nil {
		return nil, fmt.Errorf("%w: %s", api.ErrNotFound, passwordsNotSetUpSentence)
	}
	return setup, nil
}

// passwordsUnlockLockWait is how long a try waits for the tries ahead of it.
const passwordsUnlockLockWait = 10 * time.Second

// checkPasswordsProof is the one place a proof is checked, for unlocking and
// for the changes that need one. Only a wrong proof costs a try: it is written
// to the audit log and spends a token. A right proof (or a failure that says
// nothing about the proof) costs nothing. Without a token the caller is told
// to wait, and that is written to the audit log too. The tries are counted for
// the person's taps and for every other credential separately, so that wrong
// proofs from a stolen token cannot lock the person out of their own
// dashboard.
//
// The tokens are in the database, so every instance counts the same ones: a
// guesser gets the same ten tries however many instances there are. The tries
// of one person are let through one at a time, by a lock held until the
// request's transaction ends, so that many tries at once cannot all be judged
// before the first wrong one is counted. A database that cannot be reached
// refuses the try.
func (self *PasswordsResolver) checkPasswordsProof(ctx context.Context, tx db.Transaction, principal *api.Principal, proof string, isRecoveryKey bool) error {
	userId := principal.User.ID
	limiterKey := "passwords-unlock:" + passwordsLimitKey(principal)
	if err := waitForPasswordsUnlockTurn(ctx, tx, limiterKey); err != nil {
		return err
	}
	remainingTokenCount, err := tx.CountRateLimitTokens(limiterKey, passwordUnlockFailuresPerHour/3600.0, passwordUnlockFailuresBurst, time.Now())
	if err != nil {
		return err
	}
	if remainingTokenCount < 1 {
		// A try turned away is written down too: a run of them is what a
		// guess at the passphrase looks like from outside.
		if err := tx.RecordPasswordsUnlockRefused(userId, isRecoveryKey); err != nil {
			return err
		}
		return api.ErrTooManyRequests
	}
	isRight, err := tx.CheckPasswordsProof(userId, proof, isRecoveryKey)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return fmt.Errorf("%w: %s", api.ErrNotFound, passwordsNotSetUpSentence)
		}
		return err
	}
	if isRight {
		return nil
	}
	if _, err := tx.TakeRateLimitToken(limiterKey, passwordUnlockFailuresPerHour/3600.0, passwordUnlockFailuresBurst, time.Now()); err != nil {
		return err
	}
	if err := tx.RecordPasswordsUnlockFailure(userId, isRecoveryKey); err != nil {
		return err
	}
	if isRecoveryKey {
		return fmt.Errorf("%w: %s", api.ErrInvalidCredential, passwordsWrongRecoveryKeySentence)
	}
	return fmt.Errorf("%w: %s", api.ErrInvalidCredential, passwordsWrongPassphraseSentence)
}

// waitForPasswordsUnlockTurn takes the lock on one person's tries (and kind of
// credential) for the rest of the transaction, waiting for the tries ahead of
// it, which may be running on another instance. A try that waits longer than
// passwordsUnlockLockWait is turned away.
func waitForPasswordsUnlockTurn(ctx context.Context, tx db.Transaction, limiterKey string) error {
	lockKey := db.LockKey(limiterKey)
	deadline := time.Now().Add(passwordsUnlockLockWait)
	// From a few milliseconds, which is how long a try ahead takes, to a
	// tenth of a second: many tries waiting at once do not each ask the
	// database two hundred times a second.
	pause := 5 * time.Millisecond
	for {
		isLocked, err := tx.TryAdvisoryLock(lockKey)
		if err != nil {
			return err
		}
		if isLocked {
			return nil
		}
		if time.Now().After(deadline) {
			return api.ErrTooManyRequests
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
		pause = min(2*pause, 100*time.Millisecond)
	}
}

func validatePasswordsSecrets(accountKey, proofHash string) error {
	if !isSealedText(accountKey, passwordsKeyMostBytes) {
		return passwordsInvalid("the account key must be the JSON a device sealed")
	}
	if !isProofHashText(proofHash) {
		return passwordsInvalid("a proof hash is base64 of a SHA-256 hash")
	}
	return nil
}

func validatePasswordsPassphrase(accountKey, salt string, iterationCount int, proofHash string) error {
	if err := validatePasswordsSecrets(accountKey, proofHash); err != nil {
		return err
	}
	if !isPasswordsSalt(salt) {
		return passwordsInvalid("passphraseSalt is base64 of 8 to 64 bytes")
	}
	// The same range every client enforces before it derives a key: too low
	// is cheap to guess a passphrase from, too high keeps a device busy for
	// hours.
	if passwords.CheckIterationCount(iterationCount) != nil {
		return passwordsInvalid("passphraseIterationCount is from %d to %d", passwords.MinimumIterationCount, passwords.MaximumIterationCount)
	}
	return nil
}

func (self *PasswordsResolver) ReadPasswordsSetup(ctx context.Context) (*PasswordsSetupView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	return self.describePasswordsSetup(api.ContextTransaction(ctx), principal.User.ID)
}

func (self *PasswordsResolver) SetUpPasswords(ctx context.Context, arguments SetUpPasswordsArguments) (*PasswordsSetupView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePasswordsTap(principal); err != nil {
		return nil, err
	}
	input := arguments.Input
	if err := validatePasswordsPassphrase(input.AccountKeyByPassphrase, input.PassphraseSalt, input.PassphraseIterationCount, input.PassphraseProofHash); err != nil {
		return nil, err
	}
	if err := validatePasswordsSecrets(input.AccountKeyByRecoveryKey, input.RecoveryKeyProofHash); err != nil {
		return nil, err
	}
	if !isPasswordsPublicKey(input.PublicKey) {
		return nil, passwordsInvalid("publicKey is base64 of a P-256 point in its 65 byte form")
	}
	if !isSealedText(input.PrivateKeyByAccountKey, passwordsKeyMostBytes) {
		return nil, passwordsInvalid("the private key must be the JSON a device sealed")
	}
	tx := api.ContextTransaction(ctx)
	if _, err := tx.CreatePasswordsSetup(&models.PasswordSetup{
		UserID: principal.User.ID, AccountKeyByPassphrase: input.AccountKeyByPassphrase, PassphraseSalt: input.PassphraseSalt,
		PassphraseIterationCount: input.PassphraseIterationCount, PassphraseProofHash: input.PassphraseProofHash,
		AccountKeyByRecoveryKey: input.AccountKeyByRecoveryKey, RecoveryKeyProofHash: input.RecoveryKeyProofHash,
		PublicKey: input.PublicKey, PrivateKeyByAccountKey: input.PrivateKeyByAccountKey,
	}); err != nil {
		return nil, PasswordsFailure(err)
	}
	return self.describePasswordsSetup(tx, principal.User.ID)
}

func (self *PasswordsResolver) UnlockPasswords(ctx context.Context, arguments UnlockPasswordsArguments) (*PasswordsUnlockView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	isRecoveryKey := arguments.IsRecoveryKey != nil && *arguments.IsRecoveryKey
	tx := api.ContextTransaction(ctx)
	// The audit event of a wrong proof, or of a try turned away, is written in
	// the request's transaction, which commits whatever the answer is.
	if err := self.checkPasswordsProof(ctx, tx, principal, arguments.Proof, isRecoveryKey); err != nil {
		return nil, err
	}
	if err := tx.RecordPasswordsUnlocked(principal.User.ID, isRecoveryKey); err != nil {
		return nil, err
	}
	setup, err := tx.GetPasswordsSetup(principal.User.ID)
	if err != nil {
		return nil, err
	}
	if setup == nil {
		return nil, api.ErrNotFound
	}
	accountKeyWrapped := setup.AccountKeyByPassphrase
	if isRecoveryKey {
		accountKeyWrapped = setup.AccountKeyByRecoveryKey
	}
	return &PasswordsUnlockView{AccountKeyWrapped: accountKeyWrapped, PrivateKeyByAccountKey: setup.PrivateKeyByAccountKey, PublicKey: setup.PublicKey}, nil
}

func (self *PasswordsResolver) ChangePasswordsPassphrase(ctx context.Context, arguments ChangePasswordsPassphraseArguments) (*PasswordsSetupView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePasswordsTap(principal); err != nil {
		return nil, err
	}
	input := arguments.Input
	if err := validatePasswordsPassphrase(input.AccountKeyByPassphrase, input.PassphraseSalt, input.PassphraseIterationCount, input.PassphraseProofHash); err != nil {
		return nil, err
	}
	tx := api.ContextTransaction(ctx)
	if err := self.checkPasswordsProof(ctx, tx, principal, input.Proof, input.IsRecoveryKey != nil && *input.IsRecoveryKey); err != nil {
		return nil, err
	}
	if _, err := tx.ChangePasswordsPassphrase(principal.User.ID, &models.PasswordPassphraseChange{
		AccountKeyByPassphrase: input.AccountKeyByPassphrase, PassphraseSalt: input.PassphraseSalt,
		PassphraseIterationCount: input.PassphraseIterationCount, PassphraseProofHash: input.PassphraseProofHash,
	}); err != nil {
		return nil, PasswordsFailure(err)
	}
	return self.describePasswordsSetup(tx, principal.User.ID)
}

func (self *PasswordsResolver) ReplacePasswordsRecoveryKey(ctx context.Context, arguments ReplacePasswordsRecoveryKeyArguments) (*PasswordsSetupView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePasswordsTap(principal); err != nil {
		return nil, err
	}
	input := arguments.Input
	if err := validatePasswordsSecrets(input.AccountKeyByRecoveryKey, input.RecoveryKeyProofHash); err != nil {
		return nil, err
	}
	tx := api.ContextTransaction(ctx)
	if err := self.checkPasswordsProof(ctx, tx, principal, input.Proof, false); err != nil {
		return nil, err
	}
	if _, err := tx.ReplacePasswordsRecoveryKey(principal.User.ID, input.AccountKeyByRecoveryKey, input.RecoveryKeyProofHash); err != nil {
		return nil, PasswordsFailure(err)
	}
	return self.describePasswordsSetup(tx, principal.User.ID)
}

func (self *PasswordsResolver) UpdatePasswordsSettings(ctx context.Context, arguments UpdatePasswordsSettingsArguments) (*PasswordsSetupView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if arguments.LockAfterMinutes < models.PasswordsLockAfterMinutesLeast || arguments.LockAfterMinutes > models.PasswordsLockAfterMinutesMost {
		return nil, passwordsInvalid("lockAfterMinutes is from %d to %d", models.PasswordsLockAfterMinutesLeast, models.PasswordsLockAfterMinutesMost)
	}
	tx := api.ContextTransaction(ctx)
	if _, err := requirePasswordsSetUp(tx, principal.User.ID); err != nil {
		return nil, err
	}
	// A longer time keeps every device unlocked for longer, which a token
	// could do to leave one open for a week: that is a person's tap. A shorter
	// one only asks for the passphrase sooner. Whether it is longer is decided
	// by the database, on the row it has locked, so that the tap is not judged
	// on a time another change is about to replace.
	if _, err := tx.SetPasswordsLockAfterMinutes(principal.User.ID, arguments.LockAfterMinutes, principal.IsPersonsTap()); err != nil {
		return nil, PasswordsFailure(err)
	}
	return self.describePasswordsSetup(tx, principal.User.ID)
}

func (self *PasswordsResolver) ErasePasswords(ctx context.Context) (bool, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return false, err
	}
	if err := requirePasswordsTap(principal); err != nil {
		return false, err
	}
	if _, err := api.ContextTransaction(ctx).ErasePasswords(principal.User.ID); err != nil {
		return false, PasswordsFailure(err)
	}
	return true, nil
}

func (self *PasswordsResolver) ListPasswordItems(ctx context.Context, arguments ListPasswordItemsArguments) (*PasswordItemListView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	release, err := self.takePasswordsListing(principal)
	if err != nil {
		return nil, err
	}
	if !holdUntilResponseIsWritten(ctx, release) {
		defer release()
	}
	limitPasswordsListWrite(ctx)
	var sinceRevision int64
	if arguments.SinceRevision != nil && *arguments.SinceRevision > 0 {
		sinceRevision = *arguments.SinceRevision
	}
	list, err := api.ContextTransaction(ctx).ListPasswordItems(principal.User.ID, sinceRevision)
	if err != nil {
		return nil, PasswordsFailure(err)
	}
	view := &PasswordItemListView{Items: make([]*PasswordItemView, 0, len(list.Items)), ItemIDs: list.ItemIDs, Revision: list.Revision}
	if view.ItemIDs == nil {
		view.ItemIDs = []string{}
	}
	for _, item := range list.Items {
		view.Items = append(view.Items, describePasswordItem(item))
	}
	return view, nil
}

func (self *PasswordsResolver) ListPasswordRecipients(ctx context.Context, arguments ListPasswordRecipientsArguments) ([]*PasswordRecipientView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	granteeUserId, granteeCircleId := strings.TrimSpace(arguments.GranteeUserID), strings.TrimSpace(arguments.GranteeCircleID)
	if (granteeUserId == "") == (granteeCircleId == "") {
		return nil, passwordsInvalid("ask about one person or one circle")
	}
	if granteeUserId == principal.User.ID {
		return nil, passwordsInvalid("ask about somebody else")
	}
	recipients, err := api.ContextTransaction(ctx).ListPasswordRecipients(principal.User.ID, granteeUserId, granteeCircleId)
	if err != nil {
		// Not a circle in common, a person who does not exist, a circle the
		// caller is not in: all the same answer.
		return nil, PasswordsFailure(err)
	}
	return describePasswordRecipients(recipients), nil
}

func (self *PasswordsResolver) ListWaitingPasswordShares(ctx context.Context) ([]*PasswordWaitingShareView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	release, err := self.takePasswordsListing(principal)
	if err != nil {
		return nil, err
	}
	if !holdUntilResponseIsWritten(ctx, release) {
		defer release()
	}
	limitPasswordsListWrite(ctx)
	waiting, err := api.ContextTransaction(ctx).ListWaitingPasswordShares(principal.User.ID)
	if err != nil {
		return nil, PasswordsFailure(err)
	}
	views := make([]*PasswordWaitingShareView, 0, len(waiting))
	for _, share := range waiting {
		views = append(views, &PasswordWaitingShareView{
			ItemID: share.ItemID, Recipient: describePasswordRecipient(share.Recipient), HasMoreWaiting: share.HasMoreWaiting,
		})
	}
	return views, nil
}

func (self *PasswordsResolver) ReadPasswordsAgentKey(ctx context.Context) (string, error) {
	if _, err := self.requirePasswordsPerson(ctx); err != nil {
		return "", err
	}
	tx := api.ContextTransaction(ctx)
	key, err := tx.GetPasswordAgentKey()
	if err != nil {
		return "", err
	}
	if key != nil {
		return key.PublicKey, nil
	}
	if self.Config == nil {
		return "", errorprefix.New("apigraph: the server has no secret to seal the agent key with")
	}
	box, err := secretbox.New(self.Config.Current().Secret(), models.PasswordAgentKeyLabel)
	if err != nil {
		return "", errorprefix.Errorf("apigraph: the agent key cannot be sealed: %w", err)
	}
	privateKey, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	sealed, err := box.Seal(privateKey.Bytes())
	if err != nil {
		return "", err
	}
	// If another request made one first, the stored key is the one answered.
	stored, err := tx.CreatePasswordAgentKey(&models.PasswordAgentKey{
		PublicKey: base64.StdEncoding.EncodeToString(privateKey.PublicKey().Bytes()), PrivateKeySealed: sealed,
	})
	if err != nil {
		return "", err
	}
	return stored.PublicKey, nil
}

func (self *PasswordsResolver) SavePasswordItem(ctx context.Context, arguments SavePasswordItemArguments) (*PasswordItemView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if err := self.takePasswordsWrite(principal, 1); err != nil {
		return nil, err
	}
	input := arguments.Input
	if !passwordItemIdPattern.MatchString(input.ID) {
		return nil, passwordsInvalid("id is a lower case UUID made by the device")
	}
	if !models.PasswordItemKind(input.ItemKind).IsValid() {
		return nil, passwordsInvalid("itemKind is login, card or note")
	}
	if !isSealedText(input.EncryptedFields, passwordsFieldsMostBytes) {
		return nil, passwordsInvalid("encryptedFields must be the JSON a device sealed, at most %d bytes", passwordsFieldsMostBytes)
	}
	if !isSealedText(input.ItemKey, passwordsKeyMostBytes) {
		return nil, passwordsInvalid("itemKey must be the JSON a device sealed")
	}
	tx := api.ContextTransaction(ctx)
	if _, err := requirePasswordsSetUp(tx, principal.User.ID); err != nil {
		return nil, err
	}
	saved, err := tx.SavePasswordItem(&models.PasswordItem{
		ID: input.ID, OwnerUserID: principal.User.ID, ItemKind: models.PasswordItemKind(input.ItemKind),
		EncryptedFields: input.EncryptedFields, ItemKeyByAccountKey: input.ItemKey,
		IsSavedByPerson: principal.IsPersonsTap(),
	}, input.BaseRevision)
	if err != nil {
		return nil, PasswordsFailure(err)
	}
	return self.ownedPasswordItemView(tx, principal.User.ID, saved.ID)
}

// ownedPasswordItemView is the caller's item as the owner reads it, with its
// shares.
func (self *PasswordsResolver) ownedPasswordItemView(tx db.Transaction, ownerUserId, itemId string) (*PasswordItemView, error) {
	item, err := tx.GetPasswordItem(ownerUserId, itemId)
	if err != nil {
		return nil, PasswordsFailure(err)
	}
	return describePasswordItem(item), nil
}

func (self *PasswordsResolver) DeletePasswordItem(ctx context.Context, arguments PasswordItemIDArguments) (*PasswordItemView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if err := self.takePasswordsWrite(principal, 1); err != nil {
		return nil, err
	}
	deleted, err := api.ContextTransaction(ctx).DeletePasswordItem(principal.User.ID, strings.TrimSpace(arguments.ID), principal.IsPersonsTap())
	if err != nil {
		return nil, PasswordsFailure(err)
	}
	return describePasswordItem(deleted), nil
}

func (self *PasswordsResolver) PurgePasswordItem(ctx context.Context, arguments PasswordItemIDArguments) (bool, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return false, err
	}
	// Gone for good, with the old versions that could bring it back: a
	// person's tap, as erasing is.
	if err := requirePasswordsTap(principal); err != nil {
		return false, err
	}
	if err := self.takePasswordsWrite(principal, 1); err != nil {
		return false, err
	}
	if err := api.ContextTransaction(ctx).PurgePasswordItem(principal.User.ID, strings.TrimSpace(arguments.ID)); err != nil {
		return false, PasswordsFailure(err)
	}
	return true, nil
}

func (self *PasswordsResolver) RestorePasswordItem(ctx context.Context, arguments PasswordItemIDArguments) (*PasswordItemView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if err := self.takePasswordsWrite(principal, 1); err != nil {
		return nil, err
	}
	// Its old shares reach their recipients again: decided in the database as
	// adding a grantee is, from the person's tap.
	restored, err := api.ContextTransaction(ctx).RestorePasswordItem(principal.User.ID, strings.TrimSpace(arguments.ID), principal.IsPersonsTap())
	if err != nil {
		return nil, PasswordsFailure(err)
	}
	return describePasswordItem(restored), nil
}

func (self *PasswordsResolver) ListPasswordItemVersions(ctx context.Context, arguments ListPasswordItemVersionsArguments) ([]*PasswordItemVersionView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	// Sealed content of every earlier save, which only the person's own tap
	// has a use for.
	if err := requirePasswordsTap(principal); err != nil {
		return nil, err
	}
	versions, err := api.ContextTransaction(ctx).ListPasswordItemVersions(principal.User.ID, strings.TrimSpace(arguments.ItemID))
	if err != nil {
		return nil, PasswordsFailure(err)
	}
	views := make([]*PasswordItemVersionView, 0, len(versions))
	for _, version := range versions {
		views = append(views, &PasswordItemVersionView{
			VersionID: strconv.FormatInt(version.Revision, 10), SavedAt: version.ReplacedAt, IsSavedByPerson: version.IsSavedByPerson,
			EncryptedFields: version.EncryptedFields, ItemKey: version.ItemKeyByAccountKey, ItemKind: string(version.ItemKind),
		})
	}
	return views, nil
}

func (self *PasswordsResolver) RestorePasswordItemVersion(ctx context.Context, arguments RestorePasswordItemVersionArguments) (*PasswordItemView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	// The restored key may be one that people since removed from the item still
	// hold: the person's own tap, which the device then follows with a new key.
	if err := requirePasswordsTap(principal); err != nil {
		return nil, err
	}
	if err := self.takePasswordsWrite(principal, 1); err != nil {
		return nil, err
	}
	itemId := strings.TrimSpace(arguments.ItemID)
	if !passwordItemIdPattern.MatchString(itemId) {
		return nil, passwordsInvalid("itemId is the lower case UUID of the item")
	}
	versionRevision, err := strconv.ParseInt(strings.TrimSpace(arguments.VersionID), 10, 64)
	if err != nil || versionRevision < 1 {
		return nil, passwordsInvalid("versionId is one that ListPasswordItemVersions gave")
	}
	if arguments.BaseRevision < 1 {
		return nil, passwordsInvalid("baseRevision is the revision the device read")
	}
	tx := api.ContextTransaction(ctx)
	if _, err := requirePasswordsSetUp(tx, principal.User.ID); err != nil {
		return nil, err
	}
	restored, err := tx.RestorePasswordItemVersion(principal.User.ID, itemId, versionRevision, arguments.BaseRevision, principal.IsPersonsTap())
	if err != nil {
		return nil, PasswordsFailure(err)
	}
	return describePasswordItem(restored), nil
}

func (self *PasswordsResolver) SetPasswordItemShares(ctx context.Context, arguments SetPasswordItemSharesArguments) (*PasswordItemView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if err := self.takePasswordsWrite(principal, 1); err != nil {
		return nil, err
	}
	input := arguments.Input
	itemId := strings.TrimSpace(input.ItemID)
	if len(input.Grantees) > passwordShareGranteesMost || len(input.Keys) > passwordShareKeysMost {
		return nil, passwordsInvalid("at most %d grantees and %d keys at a time", passwordShareGranteesMost, passwordShareKeysMost)
	}
	grantees := make([]models.PasswordShareGrantee, 0, len(input.Grantees))
	for _, grantee := range input.Grantees {
		granteeUserId, granteeCircleId := strings.TrimSpace(grantee.GranteeUserID), strings.TrimSpace(grantee.GranteeCircleID)
		if (granteeUserId == "") == (granteeCircleId == "") {
			return nil, passwordsInvalid("share with one person or one circle")
		}
		if granteeUserId == principal.User.ID {
			return nil, passwordsInvalid("an item is already the owner's")
		}
		grantees = append(grantees, models.PasswordShareGrantee{GranteeUserID: granteeUserId, GranteeCircleID: granteeCircleId})
	}
	keys, err := passwordShareKeysOf(itemId, input.Keys)
	if err != nil {
		return nil, err
	}
	tx := api.ContextTransaction(ctx)
	// Adding somebody to who may be given an item's key is disclosing a
	// password to them, a person's tap. Narrowing or keeping the same
	// discloses nothing and is open to every sign-in. The database decides it,
	// once it holds the locks, from the shares as they are then.
	if _, err := tx.SetPasswordItemShares(principal.User.ID, itemId, grantees, keys, principal.IsPersonsTap()); err != nil {
		// Not a circle in common, a person who does not exist, a circle the
		// caller is not in, a key for somebody not reached: all not found.
		return nil, PasswordsFailure(err)
	}
	return self.ownedPasswordItemView(tx, principal.User.ID, itemId)
}

// passwordShareKeysOf checks the keys of a call and makes them models. The
// item identifier is that of the call for SetPasswordItemShares, which names
// the item once. Every key names the item key it was sealed from, as
// AddPasswordShareKeys requires.
func passwordShareKeysOf(itemId string, keys []PasswordShareKey) ([]*models.PasswordShareKey, error) {
	made := make([]*models.PasswordShareKey, 0, len(keys))
	for _, key := range keys {
		if key.ItemKey == nil || !isSealedText(*key.ItemKey, passwordsKeyMostBytes) {
			return nil, passwordsInvalid("itemKey is the item key the device opened, as the item shows it")
		}
		checked, err := checkedPasswordShareKey(itemId, key.RecipientUserID, key.ItemKeyByRecipientKey, key.RecipientPublicKey)
		if err != nil {
			return nil, err
		}
		checked.ItemKeyByAccountKey = *key.ItemKey
		made = append(made, checked)
	}
	return made, nil
}

func checkedPasswordShareKey(itemId, recipientUserId, itemKeyByRecipientKey, recipientPublicKey string) (*models.PasswordShareKey, error) {
	recipientUserId = strings.TrimSpace(recipientUserId)
	if recipientUserId == "" {
		return nil, passwordsInvalid("a key names the recipient")
	}
	if !isSealedKeyForKeyPairText(itemKeyByRecipientKey) {
		return nil, passwordsInvalid("itemKeyByRecipientKey must be the JSON a device sealed for the recipient's key, from a 32 byte item key")
	}
	if !isPasswordsPublicKey(recipientPublicKey) {
		return nil, passwordsInvalid("recipientPublicKey is base64 of a P-256 point in its 65 byte form")
	}
	return &models.PasswordShareKey{
		ItemID: itemId, RecipientUserID: recipientUserId, ItemKeyByRecipientKey: itemKeyByRecipientKey, RecipientPublicKey: recipientPublicKey,
	}, nil
}

func (self *PasswordsResolver) AddPasswordShareKeys(ctx context.Context, arguments AddPasswordShareKeysArguments) (int, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return 0, err
	}
	if len(arguments.Keys) > passwordShareKeysMost {
		return 0, passwordsInvalid("at most %d keys at a time", passwordShareKeysMost)
	}
	// One write for each item the call names: a call is not cheaper than the
	// same changes made one by one.
	namedItemIds := map[string]bool{}
	for _, key := range arguments.Keys {
		namedItemIds[strings.TrimSpace(key.ItemID)] = true
	}
	if err := self.takePasswordsWrite(principal, len(namedItemIds)); err != nil {
		return 0, err
	}
	keys := make([]*models.PasswordShareKey, 0, len(arguments.Keys))
	for _, key := range arguments.Keys {
		itemId := strings.TrimSpace(key.ItemID)
		if itemId == "" {
			return 0, passwordsInvalid("a key names the item")
		}
		if key.ItemKey == nil || !isSealedText(*key.ItemKey, passwordsKeyMostBytes) {
			return 0, passwordsInvalid("itemKey is the item key the device opened, as the item shows it")
		}
		checked, err := checkedPasswordShareKey(itemId, key.RecipientUserID, key.ItemKeyByRecipientKey, key.RecipientPublicKey)
		if err != nil {
			return 0, err
		}
		checked.ItemKeyByAccountKey = *key.ItemKey
		keys = append(keys, checked)
	}
	stored, err := api.ContextTransaction(ctx).AddPasswordShareKeys(principal.User.ID, keys, principal.IsPersonsTap())
	if err != nil {
		return 0, PasswordsFailure(err)
	}
	return stored, nil
}

func (self *PasswordsResolver) SetPasswordItemUsableByAgent(ctx context.Context, arguments SetPasswordItemUsableByAgentArguments) (*PasswordItemView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if err := self.takePasswordsWrite(principal, 1); err != nil {
		return nil, err
	}
	input := arguments.Input
	itemId := strings.TrimSpace(input.ItemID)
	itemKeyByAgentKey := ""
	if input.IsUsableByAgent {
		// Handing an item to the agent sends its password to the model's
		// provider whenever the agent signs in with it: a person's tap, as
		// turning on any consent is. Turning it off discloses nothing.
		if err := requirePasswordsTap(principal); err != nil {
			return nil, err
		}
		if input.ItemKeyByAgentKey == nil || !isSealedKeyForKeyPairText(*input.ItemKeyByAgentKey) {
			return nil, passwordsInvalid("itemKeyByAgentKey must be the JSON a device sealed for the agent key, from a 32 byte item key")
		}
		itemKeyByAgentKey = *input.ItemKeyByAgentKey
	}
	updated, err := api.ContextTransaction(ctx).SetPasswordItemUsableByAgent(principal.User.ID, itemId, input.IsUsableByAgent, itemKeyByAgentKey)
	if err != nil {
		return nil, PasswordsFailure(err)
	}
	return describePasswordItem(updated), nil
}

func (self *PasswordsResolver) RekeyPasswordItem(ctx context.Context, arguments RekeyPasswordItemArguments) (*PasswordItemView, error) {
	principal, err := self.requirePasswordsPerson(ctx)
	if err != nil {
		return nil, err
	}
	if err := self.takePasswordsWrite(principal, 1); err != nil {
		return nil, err
	}
	input := arguments.Input
	itemId := strings.TrimSpace(input.ID)
	if !passwordItemIdPattern.MatchString(itemId) {
		return nil, passwordsInvalid("id is the lower case UUID of the item")
	}
	if input.BaseRevision < 1 {
		return nil, passwordsInvalid("baseRevision is the revision the device read")
	}
	if !isSealedText(input.EncryptedFields, passwordsFieldsMostBytes) {
		return nil, passwordsInvalid("encryptedFields must be the JSON a device sealed, at most %d bytes", passwordsFieldsMostBytes)
	}
	if !isSealedText(input.ItemKey, passwordsKeyMostBytes) {
		return nil, passwordsInvalid("itemKey must be the JSON a device sealed")
	}
	if len(input.ShareKeys) > passwordShareKeysMost {
		return nil, passwordsInvalid("at most %d keys at a time", passwordShareKeysMost)
	}
	shareKeys := make([]*models.PasswordShareKey, 0, len(input.ShareKeys))
	for _, key := range input.ShareKeys {
		if strings.TrimSpace(key.ItemID) != itemId {
			return nil, passwordsInvalid("every key in a re-key is for the item being re-keyed")
		}
		checked, err := checkedPasswordShareKey(itemId, key.RecipientUserID, key.ItemKeyByRecipientKey, key.RecipientPublicKey)
		if err != nil {
			return nil, err
		}
		shareKeys = append(shareKeys, checked)
	}
	if input.ItemKeyByAgentKey != nil && !isSealedKeyForKeyPairText(*input.ItemKeyByAgentKey) {
		return nil, passwordsInvalid("itemKeyByAgentKey must be the JSON a device sealed for the agent key, from a 32 byte item key, or null")
	}
	tx := api.ContextTransaction(ctx)
	if _, err := requirePasswordsSetUp(tx, principal.User.ID); err != nil {
		return nil, err
	}
	rekeyed, err := tx.RekeyPasswordItem(principal.User.ID, &models.PasswordItemRekey{
		ItemID: itemId, BaseRevision: input.BaseRevision, EncryptedFields: input.EncryptedFields,
		ItemKeyByAccountKey: input.ItemKey, ShareKeys: shareKeys, ItemKeyByAgentKey: input.ItemKeyByAgentKey,
		IsSavedByPerson: principal.IsPersonsTap(),
	})
	if err != nil {
		// Somebody else's item, a deleted one, a key for somebody the item
		// does not reach: not found. A key for an old public key says so.
		return nil, PasswordsFailure(err)
	}
	return describePasswordItem(rekeyed), nil
}
