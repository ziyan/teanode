package location

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// Sharing where a person is: with one person or one circle, at a level, as a
// calendar is shared. docs/subsystems/location.md says what each level shows.
// Whose location a call reaches, and at what level, is decided in one place,
// ReachLocation (location_history.go); what is here is who it is shared
// with, which is the owner's alone.

// LocationShareView is one share of the caller's location.
type LocationShareView struct {
	ID string `json:"id"`

	// Who it is shared with: a person or a circle, never both.
	GranteeUserID     *string `json:"granteeUserId"`
	GranteeUsername   string  `json:"granteeUsername"`
	GranteeName       string  `json:"granteeName"`
	GranteeCircleID   *string `json:"granteeCircleId"`
	GranteeCircleName string  `json:"granteeCircleName"`

	// current or history
	ShareLevel string `json:"shareLevel"`

	CreatedAt time.Time `json:"createdAt"`
}

// LocationEventView says that a person moved.
type LocationEventView struct {
	UserID string `json:"userId"`
}

type ShareLocationArguments struct {
	// The person to share with, who must share a circle with the caller;
	// leave out when sharing with a circle
	GranteeUserID string `json:"granteeUserId" graphapi:"nullable"`

	// The circle to share with, which the caller must be in; leave out when
	// sharing with a person
	GranteeCircleID string `json:"granteeCircleId" graphapi:"nullable"`

	// current or history
	ShareLevel string `json:"shareLevel"`
}

// isLocationShareWider says whether the share gives its grantee more than the
// person's location shares did before it: there was none for them, or a lower
// level.
func isLocationShareWider(earlier []*models.LocationShare, saved *models.LocationShare) bool {
	for _, share := range earlier {
		if share.GranteeUserID == saved.GranteeUserID && share.GranteeCircleID == saved.GranteeCircleID {
			return saved.ShareLevel.Rank() > share.ShareLevel.Rank()
		}
	}
	return true
}

type UnshareLocationArguments struct {
	ShareID string `json:"shareId"`
}

func describeLocationShare(share *models.LocationShare) *LocationShareView {
	view := &LocationShareView{
		ID: share.ID, ShareLevel: string(share.ShareLevel), CreatedAt: share.CreatedAt,
		GranteeUsername: share.GranteeUsername, GranteeName: share.GranteeName, GranteeCircleName: share.GranteeCircleName,
	}
	if share.GranteeUserID != "" {
		view.GranteeUserID = &share.GranteeUserID
	}
	if share.GranteeCircleID != "" {
		view.GranteeCircleID = &share.GranteeCircleID
	}
	return view
}

func (self *LocationResolver) ListSharedLocations(ctx context.Context) ([]*LocationView, error) {
	principal, err := graphaccess.RequireLocationPerson(ctx)
	if err != nil {
		return nil, err
	}
	tx := api.ContextTransaction(ctx)
	sharers, err := tx.ListLocationSharers(principal.User.ID)
	if err != nil {
		return nil, err
	}
	// The positions, the visits in progress and the pauses of every sharer are
	// read in one query each, not three queries for every sharer.
	userIds := make([]string, 0, len(sharers))
	for _, sharer := range sharers {
		userIds = append(userIds, sharer.UserID)
	}
	latestPoints, err := tx.GetLatestLocationPoints(userIds)
	if err != nil {
		return nil, err
	}
	openVisits, err := tx.GetOpenPlaceVisits(userIds)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	pauses, err := tx.GetLocationPausesInEffect(userIds, now)
	if err != nil {
		return nil, err
	}
	mutes, err := tx.GetLocationNotificationMutes(principal.User.ID, userIds, now)
	if err != nil {
		return nil, err
	}
	views := make([]*LocationView, 0, len(sharers))
	for _, sharer := range sharers {
		user := sharer.User
		if user == nil {
			continue
		}
		view := locationViewOf(&locationReach{User: user, ShareLevel: sharer.ShareLevel}, latestPoints[user.ID], openVisits[user.ID], pauses[user.ID])
		view.GrantedShareLevel = string(sharer.GrantedShareLevel)
		view.NotificationMute = describeLocationNotificationMute(mutes[user.ID])
		views = append(views, view)
	}
	return views, nil
}

func (self *LocationResolver) ListLocationShares(ctx context.Context) ([]*LocationShareView, error) {
	principal, err := graphaccess.RequireLocationPerson(ctx)
	if err != nil {
		return nil, err
	}
	shares, err := api.ContextTransaction(ctx).ListLocationShares(principal.User.ID)
	if err != nil {
		return nil, err
	}
	views := make([]*LocationShareView, 0, len(shares))
	for _, share := range shares {
		views = append(views, describeLocationShare(share))
	}
	return views, nil
}

func (self *LocationResolver) ShareLocation(ctx context.Context, arguments ShareLocationArguments) (*LocationShareView, error) {
	principal, err := graphaccess.RequireLocationPerson(ctx)
	if err != nil {
		return nil, err
	}
	shareLevel := models.LocationShareLevel(strings.ToLower(strings.TrimSpace(arguments.ShareLevel)))
	if !shareLevel.IsGrantable() {
		return nil, fmt.Errorf("%w: location is shared at current (where you are now) or history (where you are and where you have been)", api.ErrInvalidArguments)
	}
	granteeUserId, granteeCircleId := strings.TrimSpace(arguments.GranteeUserID), strings.TrimSpace(arguments.GranteeCircleID)
	if (granteeUserId == "") == (granteeCircleId == "") {
		return nil, fmt.Errorf("%w: share with one person or one circle", api.ErrInvalidArguments)
	}
	tx := api.ContextTransaction(ctx)
	// What the grantee was given before, to tell whether this is more.
	earlier, err := tx.ListLocationShares(principal.User.ID)
	if err != nil {
		return nil, err
	}
	saved, err := tx.ShareLocation(principal.User.ID, &models.LocationShare{
		GranteeUserID: granteeUserId, GranteeCircleID: granteeCircleId, ShareLevel: shareLevel,
		CreatedByUserID: principal.User.ID,
	})
	if err != nil {
		// Not a circle in common, a person who does not exist, a circle the
		// caller is not in: all the same answer.
		return nil, graphaccess.ArgumentFailure(err)
	}
	// The people it is now shared with, or shared with at a different level,
	// are told that there is something to read.
	self.afterLocationChange(ctx, tx, principal.User.ID, nil, nil)
	if isLocationShareWider(earlier, saved) {
		if err := self.TellAboutShare(ctx, principal.User, models.ShareReceivedNote{
			SharerName: principal.User.DisplayName(), ShareKind: models.ShareKindLocation, ShareLevel: string(saved.ShareLevel),
		}, granteeUserId, granteeCircleId); err != nil {
			return nil, err
		}
	}
	shares, err := tx.ListLocationShares(principal.User.ID)
	if err != nil {
		return nil, err
	}
	for _, share := range shares {
		if share.ID == saved.ID {
			return describeLocationShare(share), nil
		}
	}
	return describeLocationShare(saved), nil
}

func (self *LocationResolver) UnshareLocation(ctx context.Context, arguments UnshareLocationArguments) (bool, error) {
	principal, err := graphaccess.RequireShareOwner(ctx)
	if err != nil {
		return false, err
	}
	tx := api.ContextTransaction(ctx)
	// Who the location reaches before and after, to tell the ones it stops
	// reaching: they are not shown the event for a location they can no longer
	// see, and their map would keep the last position.
	before, err := tx.ListLocationGrantees(principal.User.ID, models.LocationShareLevelCurrent)
	if err != nil {
		return false, err
	}
	if err := tx.UnshareLocation(principal.User.ID, strings.TrimSpace(arguments.ShareID)); err != nil {
		return false, graphaccess.ArgumentFailure(err)
	}
	after, err := tx.ListLocationGrantees(principal.User.ID, models.LocationShareLevelCurrent)
	if err != nil {
		return false, err
	}
	stillReached := map[string]bool{}
	for _, grantee := range after {
		stillReached[grantee.UserID] = true
	}
	endedForUserIds := []string{}
	for _, grantee := range before {
		if !stillReached[grantee.UserID] {
			endedForUserIds = append(endedForUserIds, grantee.UserID)
		}
	}
	userId := principal.User.ID
	tx.AfterCommit(func() {
		if err := self.Database.NotifyLocationEvent(userId, endedForUserIds...); err != nil {
			log.Warningf("cannot tell the listeners that a location was unshared: %s", err)
		}
	})
	return true, nil
}

// WatchLocationReach is called before a change of who is in which circle, and
// the function it returns after it, in the same transaction. Between them they
// find the people among userIds whose location stopped reaching somebody
// among them (leaving, being taken out and deleting a circle end the shares
// that only the circle made possible) and, once the transaction commits, tell
// each such location's listeners the way UnshareLocation does, so that a map
// that is open drops the last position instead of keeping it. Only the people
// of the circle can lose or gain a reach by it, so they are the only ones
// asked about.
func WatchLocationReach(ctx context.Context, resolver *LocationResolver, userIds []string) (func() error, error) {
	tx := api.ContextTransaction(ctx)
	before, err := locationReachAmong(tx, userIds)
	if err != nil {
		return nil, err
	}
	return func() error {
		after, err := locationReachAmong(tx, userIds)
		if err != nil {
			return err
		}
		for _, ownerUserId := range userIds {
			endedForUserIds := []string{}
			for viewerUserId := range before[ownerUserId] {
				if !after[ownerUserId][viewerUserId] {
					endedForUserIds = append(endedForUserIds, viewerUserId)
				}
			}
			if len(endedForUserIds) == 0 {
				continue
			}
			sort.Strings(endedForUserIds)
			tx.AfterCommit(func() {
				if err := resolver.Database.NotifyLocationEvent(ownerUserId, endedForUserIds...); err != nil {
					log.Warningf("cannot tell the listeners that a location stopped reaching people: %s", err)
				}
			})
		}
		return nil
	}, nil
}

// locationReachAmong is, for each of these people, which of the others their
// location reaches now.
func locationReachAmong(tx db.Transaction, userIds []string) (map[string]map[string]bool, error) {
	reach := make(map[string]map[string]bool, len(userIds))
	for _, ownerUserId := range userIds {
		reached, err := tx.FilterLocationGrantees(ownerUserId, userIds)
		if err != nil {
			return nil, err
		}
		reach[ownerUserId] = make(map[string]bool, len(reached))
		for _, viewerUserId := range reached {
			reach[ownerUserId][viewerUserId] = true
		}
	}
	return reach, nil
}

// LocationEvents tells the viewer each time a person they may see changes
// where they are or what of it is shown. Whether the viewer may see the person
// is decided again for every event, so that a person who stopped sharing, or
// who left the circle that made it possible, is not followed any longer from
// that moment, whatever the subscription was started with. At most
// locationEventSubscriptionsMost are open for one account.
func (self *LocationResolver) LocationEvents(ctx context.Context) (<-chan *LocationEventView, error) {
	var viewer *models.User
	if err := self.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		principal, err := graphaccess.RequireLocationPerson(api.ContextWithTransaction(ctx, tx))
		if err != nil {
			return err
		}
		viewer = principal.User
		return nil
	}); err != nil {
		return nil, err
	}
	received, release, err := self.locationEvents.subscribe(self.Database, viewer.ID)
	if err != nil {
		return nil, err
	}
	events := make(chan *LocationEventView)
	go func() {
		defer deferutil.Recover()
		defer close(events)
		defer release()
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-received:
				select {
				case events <- &LocationEventView{UserID: event.UserID}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return events, nil
}
