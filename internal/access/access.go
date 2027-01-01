// Package access is who may do what: the seeded roles and groups, the checks
// a resolver makes against a caller's effective permissions, and the one
// rescue path that bypasses them.
//
// The model is groups, roles, permissions and users. Roles and domains attach
// only to groups; a user in a group holds the group's roles over the group's
// domains, additively across groups. Nothing attaches to a user directly.
package access

import (
	"errors"
	"fmt"
	"github.com/ziyan/teanode/internal/util/mailparse"
	"github.com/ziyan/teanode/internal/util/security"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

var log = logging.MustGetLogger("access")

// EnsureSeeded creates the three roles and the two groups a fresh server
// starts with, when they are missing, and reports whether it made anything.
//
// Only when missing by name: a role somebody renamed or deleted is theirs to
// have renamed or deleted, and this must not put it back. The exception is a
// server with no groups at all, which is a server that has never had access
// control — every existing user goes into Administrators then, so that the
// day this lands nobody can do less than they could the day before.
func EnsureSeeded(tx db.Transaction) (bool, error) {
	roles, err := tx.ListRoles()
	if err != nil {
		return false, err
	}
	groups, err := tx.ListGroups()
	if err != nil {
		return false, err
	}
	if len(roles) > 0 || len(groups) > 0 {
		return false, nil
	}

	byName := map[string]*models.Role{}
	for _, name := range []string{models.RoleNameAdministrator, models.RoleNameOperator, models.RoleNameMember} {
		role, err := tx.CreateRole(&models.Role{
			Name:        name,
			Description: seededRoleDescription(name),
			Permissions: models.SeededRolePermissions(name),
		})
		if err != nil {
			return false, fmt.Errorf("access: cannot seed the %s role: %w", name, err)
		}
		byName[name] = role
	}

	users, err := tx.ListUsers()
	if err != nil {
		return false, err
	}
	userIds := make([]string, 0, len(users))
	for _, user := range users {
		userIds = append(userIds, user.ID)
	}

	if _, err := tx.CreateGroup(&models.Group{
		Name:        models.GroupNameAdministrators,
		Description: "Everyone here may do everything, over every domain.",
		UserIDs:     userIds,
		RoleIDs:     []string{byName[models.RoleNameAdministrator].ID},
	}); err != nil {
		return false, fmt.Errorf("access: cannot seed the %s group: %w", models.GroupNameAdministrators, err)
	}
	if _, err := tx.CreateGroup(&models.Group{
		Name:        models.GroupNameMembers,
		Description: "Everyone with a mailbox. New users join here.",
		UserIDs:     userIds,
		RoleIDs:     []string{byName[models.RoleNameMember].ID},
	}); err != nil {
		return false, fmt.Errorf("access: cannot seed the %s group: %w", models.GroupNameMembers, err)
	}
	log.Noticef("seeded the roles and groups; %d existing users are administrators", len(users))
	return true, nil
}

func seededRoleDescription(name string) string {
	switch name {
	case models.RoleNameAdministrator:
		return "Every permission, including deciding who may do what."
	case models.RoleNameOperator:
		return "Runs the server and its domains, but does not manage users, groups or roles."
	case models.RoleNameMember:
		return "Reads and sends from their own mailboxes, and nothing else."
	}
	return ""
}

// AddUserToGroups puts a user into the groups named, creating none: a group
// somebody deleted stays deleted.
func AddUserToGroups(tx db.Transaction, userId string, groupNames ...string) error {
	for _, name := range groupNames {
		group, err := tx.GetGroupByName(name)
		if err != nil {
			return err
		}
		if group == nil {
			continue
		}
		if _, err := tx.UpdateGroup(group.ID, func(group *models.Group) error {
			for _, existing := range group.UserIDs {
				if existing == userId {
					return nil
				}
			}
			group.UserIDs = append(group.UserIDs, userId)
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// Rescue puts a user into a group that holds every permission, recreating
// the Administrator role and the Administrators group if they were deleted.
// The way back for an administrator who edited themselves out; run on the
// host, against the database, with no permission check, and recorded as such.
func Rescue(tx db.Transaction, username string) error {
	user, err := tx.GetUserByUsername(username)
	if err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("access: there is no user %q", username)
	}
	role, err := tx.GetRoleByName(models.RoleNameAdministrator)
	if err != nil {
		return err
	}
	if role == nil {
		role, err = tx.CreateRole(&models.Role{
			Name:        models.RoleNameAdministrator,
			Description: seededRoleDescription(models.RoleNameAdministrator),
			Permissions: models.SeededRolePermissions(models.RoleNameAdministrator),
		})
		if err != nil {
			return err
		}
	} else if _, err := tx.UpdateRole(role.ID, func(role *models.Role) error {
		role.Permissions = models.Permissions()
		return nil
	}); err != nil {
		return err
	}
	group, err := tx.GetGroupByName(models.GroupNameAdministrators)
	if err != nil {
		return err
	}
	if group == nil {
		_, err = tx.CreateGroup(&models.Group{
			Name:        models.GroupNameAdministrators,
			Description: "Everyone here may do everything, over every domain.",
			UserIDs:     []string{user.ID},
			RoleIDs:     []string{role.ID},
		})
		return err
	}
	_, err = tx.UpdateGroup(group.ID, func(group *models.Group) error {
		if !contains(group.UserIDs, user.ID) {
			group.UserIDs = append(group.UserIDs, user.ID)
		}
		if !contains(group.RoleIDs, role.ID) {
			group.RoleIDs = append(group.RoleIDs, role.ID)
		}
		return nil
	})
	return err
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// EnsureMailbox gives a user their mailbox when they have none: "Personal",
// with the folders every mail program expects. Reports whether it made one.
func EnsureMailbox(tx db.Transaction, user *models.User) (bool, error) {
	if user == nil {
		return false, nil
	}
	mailboxes, err := tx.ListMailboxes(user.ID)
	if err != nil {
		return false, err
	}
	if len(mailboxes) > 0 {
		return false, nil
	}
	if _, err := tx.CreateMailbox(&models.Mailbox{UserID: user.ID, Name: "Personal"}); err != nil {
		return false, fmt.Errorf("access: cannot create a mailbox for %q: %w", user.Username, err)
	}
	return true, nil
}

// EnsureMailboxes gives every user who has none a mailbox: what a server
// that predates mailboxes runs on the first start with them.
func EnsureMailboxes(tx db.Transaction) (int, error) {
	users, err := tx.ListUsers()
	if err != nil {
		return 0, err
	}
	made := 0
	for _, user := range users {
		created, err := EnsureMailbox(tx, user)
		if err != nil {
			return made, err
		}
		if created {
			made++
		}
	}
	return made, nil
}

// CanReadMail says whether a person may see a message: as the operator of
// its domain, holding mail:audit over it, or as the owner of a mailbox
// holding it, with mail:read.
func CanReadMail(tx db.Transaction, user *models.User, permissions *models.EffectivePermissions, mail *models.Mail, outOfReach func(*models.Mailbox) bool) (bool, error) {
	if mail == nil || permissions == nil {
		return false, nil
	}
	if mail.DomainID != "" && permissions.HasOverDomain(models.PermissionMailAudit, mail.DomainID) {
		return true, nil
	}
	if user == nil || !permissions.Has(models.PermissionMailRead) {
		return false, nil
	}
	items, err := tx.ListItemsByMail(mail.ID)
	if err != nil || len(items) == 0 {
		return false, err
	}
	mailboxes, err := tx.ListMailboxes(user.ID)
	if err != nil {
		return false, err
	}
	owned := map[string]bool{}
	for _, mailbox := range mailboxes {
		if !outOfReach(mailbox) {
			owned[mailbox.ID] = true
		}
	}
	for _, item := range items {
		folder, err := tx.GetFolder(item.FolderID)
		if err != nil {
			return false, err
		}
		if folder != nil && owned[folder.MailboxID] {
			return true, nil
		}
	}
	return false, nil
}

// AuthenticateAppPassword is how a mail program signs in: one of the
// mailbox's addresses as the login name and an app password of that mailbox.
// Nothing else opens a mailbox this way — not the account password, not a
// passkey — and the app password is what picks the mailbox, so a person with
// two mailboxes sets up two accounts in their program.
//
// Returns the mailbox, or ErrInvalidAppPassword for every way of being
// wrong, so that a guess learns nothing about which part was.
func AuthenticateAppPassword(tx db.Transaction, username, password string) (*models.Mailbox, error) {
	mailbox, _, err := AuthenticateAppPasswordWithID(tx, username, password)
	return mailbox, err
}

// dummyPasswordHash is what a refused sign-in is compared against, so that
// refusing takes as long as checking. Made once, on first use, at the cost
// every stored hash has.
var dummyPasswordHash = sync.OnceValue(func() []byte {
	hash, err := security.HashPassword("not-a-password-anybody-holds")
	if err != nil {
		panic(err)
	}
	return hash
})

// AuthenticateAppPasswordWithID is AuthenticateAppPassword returning the app
// password that matched too, for a session that wants to check later that
// it still exists.
func AuthenticateAppPasswordWithID(tx db.Transaction, username, password string) (*models.Mailbox, *models.MailboxAppPassword, error) {
	mailbox, appPassword, _, err := AuthenticateAppPasswordCounting(tx, username, password)
	return mailbox, appPassword, err
}

// AuthenticateAppPasswordCounting is the same, and says how many password
// hashes it spent.
//
// A refusal tries every app password the mailbox has that was made before
// tags existed, and a hash costs about a sixth of a second on purpose.
// Counted as one attempt, a mailbox with twenty such devices therefore sold twenty times as much of this server's time per
// token as an empty one -- three seconds of a core for one packet, from
// anybody, on every port that takes an app password. A caller with a rate
// limiter charges it this many.
func AuthenticateAppPasswordCounting(tx db.Transaction, username, password string) (*models.Mailbox, *models.MailboxAppPassword, int, error) {
	tried := 0
	// Every way of being wrong is one answer, and takes one bcrypt: an
	// address with no mailbox behind it used to be refused at once, and an
	// address with one after a hash, which told a caller which addresses
	// have mailboxes by how long the refusal took.
	refuse := func() (*models.Mailbox, *models.MailboxAppPassword, int, error) {
		_, _ = security.VerifyPassword(dummyPasswordHash(), password)
		return nil, nil, tried + 1, ErrInvalidAppPassword
	}
	address, err := mailparse.ParseAddress(strings.TrimSpace(username))
	if err != nil {
		return refuse()
	}
	localPart, domainName := mailparse.SplitAddress(address)
	domain, err := tx.GetDomainByName(domainName)
	if err != nil {
		return nil, nil, tried, err
	}
	if domain == nil {
		return refuse()
	}
	var mailboxId string
	for _, alias := range domain.Aliases {
		if alias == nil || alias.Disabled || alias.Kind != models.AliasKindMailbox {
			continue
		}
		if models.LocalPartOfPattern(alias.Pattern) == strings.ToLower(localPart) {
			mailboxId = alias.MailboxID
			break
		}
	}
	if mailboxId == "" {
		return refuse()
	}
	mailbox, err := tx.GetMailbox(mailboxId)
	if err != nil {
		return nil, nil, tried, err
	}
	if mailbox == nil {
		return refuse()
	}
	user, err := tx.GetUser(mailbox.UserID)
	if err != nil {
		return nil, nil, tried, err
	}
	if user == nil || user.Disabled() {
		return refuse()
	}
	permissions, err := tx.EffectivePermissions(user.ID)
	if err != nil {
		return nil, nil, tried, err
	}
	if !permissions.Has(models.PermissionMailRead) {
		return refuse()
	}
	appPasswords, err := tx.ListAppPasswords(mailbox.ID)
	if err != nil {
		return nil, nil, tried, err
	}
	if len(appPasswords) == 0 {
		return refuse()
	}
	// The password says which password it is. Everything made since that was
	// written down carries a tag in front of it naming its own row, so a
	// sign-in is one lookup and one hash -- however many devices the mailbox
	// has, and whether the password is right or wrong.
	//
	// Without it the username is the only name a sign-in carries, and that is
	// the mailbox's address, the same for every device: the only way to know
	// which password was meant was to try them all.
	if selector := selectorOf(password); selector != "" {
		offered, err := tx.GetAppPasswordBySelector(mailbox.ID, selector)
		if err != nil {
			return nil, nil, tried, err
		}
		if offered != nil {
			tried++
			ok, err := security.VerifyPassword([]byte(offered.PasswordHash), password)
			if err != nil {
				return nil, nil, tried, err
			}
			if !ok {
				return nil, nil, tried, ErrInvalidAppPassword
			}
			if err := tx.TouchAppPassword(offered.ID, time.Now()); err != nil {
				return nil, nil, tried, err
			}
			return mailbox, offered, tried, nil
		}
		// A tag naming nothing is only worth trying the long way round
		// when this mailbox still holds a password made before tags
		// existed. Otherwise it is a guess, and costs one hash.
		if !anyWithoutSelector(appPasswords) {
			return refuse()
		}
	}

	// A password with no tag in it can only be one made before tags existed.
	// Trying it against the tagged ones would cost a hash apiece for nothing,
	// and would make a refusal take longer for a mailbox with more devices,
	// which names the mailboxes.
	if !anyWithoutSelector(appPasswords) {
		return refuse()
	}

	// The old way, for a password made before the tag existed. The most
	// recently used first, so the ordinary sign-in costs one hash rather
	// than as many as the mailbox has; a wrong one still costs all of them,
	// which is why the caller charges for the work rather than for the try.
	sort.SliceStable(appPasswords, func(first, second int) bool {
		return lastUsed(appPasswords[first]).After(lastUsed(appPasswords[second]))
	})
	for _, appPassword := range appPasswords {
		if strings.TrimSpace(appPassword.Selector) != "" {
			continue
		}
		tried++
		ok, err := security.VerifyPassword([]byte(appPassword.PasswordHash), password)
		if err != nil {
			return nil, nil, tried, err
		}
		if ok {
			if err := tx.TouchAppPassword(appPassword.ID, time.Now()); err != nil {
				return nil, nil, tried, err
			}
			return mailbox, appPassword, tried, nil
		}
	}
	return nil, nil, tried, ErrInvalidAppPassword
}

// selectorOf is the tag in front of a password, or empty when it carries
// none. The tag is the first group, and it is longer than the others, which
// is what tells a tagged password from one made before tags existed.
func selectorOf(password string) string {
	first, _, found := strings.Cut(strings.TrimSpace(password), "-")
	if !found || len(first) != appPasswordSelectorLength {
		return ""
	}
	for _, letter := range first {
		if !strings.ContainsRune(appPasswordAlphabet, letter) {
			return ""
		}
	}
	return first
}

// anyWithoutSelector is whether this mailbox still holds a password made
// before tags existed, which is the only reason to try every one of them.
func anyWithoutSelector(appPasswords []*models.MailboxAppPassword) bool {
	for _, appPassword := range appPasswords {
		if strings.TrimSpace(appPassword.Selector) == "" {
			return true
		}
	}
	return false
}

// appPasswordSelectorLength and appPasswordAlphabet are how a tagged password
// is written; they are here as well as where one is made because this is
// where one is read.
const (
	appPasswordSelectorLength = 6
	appPasswordAlphabet       = "abcdefghijkmnpqrstuvwxyz23456789"
)

// lastUsed is when an app password was last accepted, or when it was made.
func lastUsed(appPassword *models.MailboxAppPassword) time.Time {
	if appPassword.LastUsedAt != nil {
		return *appPassword.LastUsedAt
	}
	return appPassword.CreatedAt
}

// ErrInvalidAppPassword is every way an app-password sign-in can be wrong.
var ErrInvalidAppPassword = errors.New("access: invalid address or app password")

// MailboxMaySend says whether a mailbox's owner may send, and whether the
// address is one of the mailbox's own.
func MailboxMaySend(tx db.Transaction, mailbox *models.Mailbox, from string) (bool, error) {
	permissions, err := tx.EffectivePermissions(mailbox.UserID)
	if err != nil {
		return false, err
	}
	if !permissions.Has(models.PermissionMailSend) {
		return false, nil
	}
	for _, address := range mailbox.Addresses {
		if strings.EqualFold(address.Address, from) {
			return true, nil
		}
	}
	return false, nil
}

// --- single sign-on --------------------------------------------------------------

// IdentityClaims is what an identity provider said about the person signing
// in, in this package's terms rather than the protocol's.
type IdentityClaims struct {
	Subject  string
	Email    string
	Name     string
	Username string
	Groups   []string
}

var (
	// ErrNoAccount is a sign-in by somebody with no account here, at a
	// provider that does not make one.
	ErrNoAccount = errors.New("access: no account for this identity")

	// ErrAccountDisabled is a sign-in to an account that has been turned off.
	ErrAccountDisabled = errors.New("access: the account is disabled")
)

// SignInWithIdentity is what a single sign-on comes to once the provider has
// said who this is: the account bound to (provider, subject), or a new one
// when the provider may make accounts, with the groups that name an
// identity-provider group reconciled against what was claimed. Returns the
// user and whether they were just created.
func SignInWithIdentity(tx db.Transaction, provider string, claims *IdentityClaims, createUsers, shouldProvisionMailbox bool) (*models.User, bool, error) {
	identity, err := tx.GetIdentity(provider, claims.Subject)
	if err != nil {
		return nil, false, err
	}
	created := false
	var user *models.User
	if identity != nil {
		user, err = tx.GetUser(identity.UserID)
		if err != nil {
			return nil, false, err
		}
		if user == nil {
			// The account went and the identity somehow stayed. Treat as
			// unknown rather than resurrect it.
			if err := tx.DeleteIdentity(identity.ID); err != nil {
				return nil, false, err
			}
			identity = nil
		} else if err := tx.TouchIdentity(identity.ID, claims.Email, time.Now()); err != nil {
			return nil, false, err
		}
	}
	if identity == nil {
		if !createUsers {
			return nil, false, ErrNoAccount
		}
		user, err = createUserForIdentity(tx, claims)
		if err != nil {
			return nil, false, err
		}
		if _, err := tx.CreateIdentity(&models.UserIdentity{UserID: user.ID, Provider: provider, Subject: claims.Subject, Email: claims.Email}); err != nil {
			return nil, false, err
		}
		if shouldProvisionMailbox {
			if _, err := EnsureMailbox(tx, user); err != nil {
				return nil, false, err
			}
		}
		created = true
	}
	if user.Disabled() {
		return nil, false, ErrAccountDisabled
	}
	if err := ReconcileIDPGroups(tx, user, claims.Groups); err != nil {
		return nil, false, err
	}
	return user, created, nil
}

// createUserForIdentity makes an account for somebody the provider vouches
// for: no password, a username from what the provider called them, made
// unique if it has to be.
func createUserForIdentity(tx db.Transaction, claims *IdentityClaims) (*models.User, error) {
	base := strings.ToLower(strings.TrimSpace(claims.Username))
	if base == "" && claims.Email != "" {
		base, _ = mailparse.SplitAddress(strings.ToLower(claims.Email))
	}
	base = usernameCharacters.ReplaceAllString(base, "")
	if base == "" {
		base = "user"
	}
	username := base
	for attempt := 2; attempt < 1000; attempt++ {
		existing, err := tx.GetUserByUsername(username)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			break
		}
		username = fmt.Sprintf("%s%d", base, attempt)
	}
	return tx.CreateUser(&models.User{
		Username: username,
		Name:     strings.TrimSpace(claims.Name),
		Email:    strings.TrimSpace(claims.Email),
	})
}

// usernameCharacters is what may not be in a username made from a claim.
var usernameCharacters = regexp.MustCompile(`[^a-z0-9._-]`)

// ReconcileIDPGroups puts the user in every group whose idpGroup the
// provider claimed and takes them out of every group whose idpGroup it did
// not. Groups with no idpGroup are never touched: those are managed here.
func ReconcileIDPGroups(tx db.Transaction, user *models.User, claimed []string) error {
	groups, err := tx.ListGroups()
	if err != nil {
		return err
	}
	claimedSet := map[string]bool{}
	for _, name := range claimed {
		claimedSet[strings.ToLower(strings.TrimSpace(name))] = true
	}
	memberships := map[string]bool{}
	for _, groupId := range user.GroupIDs {
		memberships[groupId] = true
	}
	changed := false
	for _, group := range groups {
		if group.IDPGroup == "" {
			continue
		}
		should := claimedSet[strings.ToLower(strings.TrimSpace(group.IDPGroup))]
		if should != memberships[group.ID] {
			memberships[group.ID] = should
			changed = true
		}
	}
	if !changed {
		return nil
	}
	groupIds := make([]string, 0, len(memberships))
	for groupId, member := range memberships {
		if member {
			groupIds = append(groupIds, groupId)
		}
	}
	sort.Strings(groupIds)
	updated, err := tx.UpdateUser(user.ID, func(current *models.User) error {
		current.GroupIDs = groupIds
		return nil
	})
	if err != nil {
		return err
	}
	*user = *updated
	return nil
}

// MailboxMayWrite says whether a mailbox's owner may change its mail:
// flag, move, delete, file, and add to it. A mail program signed in with
// an app password holds no more than the owner does in the dashboard.
func MailboxMayWrite(tx db.Transaction, mailbox *models.Mailbox) (bool, error) {
	if mailbox == nil {
		return false, nil
	}
	permissions, err := tx.EffectivePermissions(mailbox.UserID)
	if err != nil {
		return false, err
	}
	return permissions.Has(models.PermissionMailWrite), nil
}

// AppPasswordStillValid says whether a session signed in with an app
// password may go on: the password exists, the mailbox exists, and its
// owner is enabled and may still read mail.
func AppPasswordStillValid(tx db.Transaction, appPasswordId string) (bool, error) {
	appPassword, err := tx.GetAppPassword(appPasswordId)
	if err != nil || appPassword == nil {
		return false, err
	}
	mailbox, err := tx.GetMailbox(appPassword.MailboxID)
	if err != nil || mailbox == nil {
		return false, err
	}
	user, err := tx.GetUser(mailbox.UserID)
	if err != nil || user == nil || user.Disabled() {
		return false, err
	}
	permissions, err := tx.EffectivePermissions(user.ID)
	if err != nil {
		return false, err
	}
	return permissions.Has(models.PermissionMailRead), nil
}
