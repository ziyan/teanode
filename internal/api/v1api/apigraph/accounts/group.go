package accounts

import (
	"context"
	"fmt"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/models"
)

type GroupQuery interface {
	// List every Group, with its users, roles and domains. Needs
	// group:manage or user:manage: a user's page shows their groups.
	ListGroups(ctx context.Context) ([]*models.Group, error)
}

type GroupMutation interface {
	// Add a Group
	CreateGroup(ctx context.Context, arguments CreateGroupArguments) (*models.Group, error)

	// Change a Group: its name, description, identity provider group, and
	// which users, roles and domains it has, each replacing the current list
	UpdateGroup(ctx context.Context, arguments UpdateGroupArguments) (*models.Group, error)

	// Remove a Group. Its users keep their accounts and lose what the group
	// gave them.
	DeleteGroup(ctx context.Context, arguments DeleteGroupArguments) error
}

// requireGroupReader is whoever may see the groups: those who edit them, and
// those who put users in them.
func (self *AccountsResolver) requireGroupReader(ctx context.Context) (*api.Principal, error) {
	principal, err := graphaccess.RequireSignedIn(ctx)
	if err != nil {
		return nil, err
	}
	if !principal.Permissions.Has(models.PermissionGroupManage) && !principal.Permissions.Has(models.PermissionUserManage) {
		return nil, api.ErrNotFound
	}
	return principal, nil
}

func (self *AccountsResolver) ListGroups(ctx context.Context) ([]*models.Group, error) {
	if _, err := self.requireGroupReader(ctx); err != nil {
		return nil, err
	}
	return api.ContextTransaction(ctx).ListGroups()
}

type CreateGroupArguments struct {
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	IDPGroup    *string   `json:"idpGroup"`
	UserIDs     *[]string `json:"userIds"`
	RoleIDs     *[]string `json:"roleIds"`
	DomainIDs   *[]string `json:"domainIds"`
}

func (self *AccountsResolver) CreateGroup(ctx context.Context, arguments CreateGroupArguments) (*models.Group, error) {
	if _, err := graphaccess.RequirePermission(ctx, models.PermissionGroupManage); err != nil {
		return nil, err
	}
	group := &models.Group{Name: strings.TrimSpace(arguments.Name)}
	if arguments.Description != nil {
		group.Description = strings.TrimSpace(*arguments.Description)
	}
	if arguments.IDPGroup != nil {
		group.IDPGroup = strings.TrimSpace(*arguments.IDPGroup)
	}
	if arguments.UserIDs != nil {
		group.UserIDs = *arguments.UserIDs
	}
	if arguments.RoleIDs != nil {
		group.RoleIDs = *arguments.RoleIDs
	}
	if arguments.DomainIDs != nil {
		group.DomainIDs = *arguments.DomainIDs
	}
	// Bounded by what the caller holds. A group carries its roles, so
	// creating one that carries everything and putting yourself in it is
	// administrator from the next request onwards -- the same sentence
	// mayWrite exists to stop on the role side, reached from the other end
	// without ever writing a role.
	if err := self.mayCarry(ctx, group.RoleIDs, group.DomainIDs); err != nil {
		return nil, err
	}
	created, err := api.ContextTransaction(ctx).CreateGroup(group)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	log.Noticef("%s created the group %q", self.OperatorName(ctx), created.Name)
	return created, nil
}

type UpdateGroupArguments struct {
	GroupID     string    `json:"groupId"`
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	IDPGroup    *string   `json:"idpGroup"`
	UserIDs     *[]string `json:"userIds"`
	RoleIDs     *[]string `json:"roleIds"`
	DomainIDs   *[]string `json:"domainIds"`
}

// mayHandOut refuses to let somebody put a person into a group that holds
// more than they hold themselves.
//
// Changing who is in a group is deciding what those people may do, and
// somebody may not give away what they have not got -- least of all to
// themselves. The console is exempt: it is the account that bootstraps the
// server and holds everything by construction.
// mayCarry refuses a group that would carry more than the caller holds.
//
// mayHandOut asks what a group carries as it stands, which answers the
// question for a membership change and the wrong question for a change to
// the roles themselves -- and no question at all for a group being created.
func (self *AccountsResolver) mayCarry(ctx context.Context, roleIds, domainIds []string) error {
	principal, err := graphaccess.RequireSignedIn(ctx)
	if err != nil {
		return err
	}
	carried, err := api.ContextTransaction(ctx).ProposedGroupPermissions(roleIds, domainIds)
	if err != nil {
		return graphaccess.TranslateError(err)
	}
	if principal.Permissions.Covers(carried) {
		return nil
	}
	return fmt.Errorf("%w: that would carry permissions you do not hold, which is not yours to hand out",
		api.ErrPermissionDenied)
}

func (self *AccountsResolver) mayHandOut(ctx context.Context, principal *api.Principal, groupId string) error {
	carried, err := api.ContextTransaction(ctx).GroupPermissions(groupId)
	if err != nil {
		return graphaccess.TranslateError(err)
	}
	if principal.Permissions.Covers(carried) {
		return nil
	}
	return fmt.Errorf("%w: that group holds permissions you do not, so its membership is not yours to change",
		api.ErrPermissionDenied)
}

func (self *AccountsResolver) UpdateGroup(ctx context.Context, arguments UpdateGroupArguments) (*models.Group, error) {
	principal, err := graphaccess.RequireSignedIn(ctx)
	if err != nil {
		return nil, err
	}
	// Changing who is in a group needs user:manage; changing what the group
	// is and does needs group:manage. Somebody with only the first may not
	// touch the roles or domains, which is where the reach comes from.
	membershipOnly := arguments.Name == nil && arguments.Description == nil && arguments.IDPGroup == nil &&
		arguments.RoleIDs == nil && arguments.DomainIDs == nil
	if membershipOnly {
		if !principal.Permissions.Has(models.PermissionGroupManage) && !principal.Permissions.Has(models.PermissionUserManage) {
			return nil, api.ErrNotFound
		}
	} else if !principal.Permissions.Has(models.PermissionGroupManage) {
		return nil, api.ErrNotFound
	}
	// And nobody hands out more than they hold.
	//
	// The comment above used to say that somebody with only user:manage
	// cannot touch the roles or the domains, "which is where the reach comes
	// from". The reach is the membership: a group already carries its roles,
	// so adding yourself to the one that carries everything is administrator
	// from the next request onwards, without touching a role at all.
	if arguments.UserIDs != nil {
		if err := self.mayHandOut(ctx, principal, arguments.GroupID); err != nil {
			return nil, err
		}
	}
	// And the roles, which mayHandOut above cannot speak for: it asks what
	// the group carries now, so a call that changes the roles and the
	// membership together passed on a group that carried nothing yet.
	if arguments.RoleIDs != nil || arguments.DomainIDs != nil {
		existing, err := api.ContextTransaction(ctx).GetGroup(arguments.GroupID)
		if err != nil {
			return nil, graphaccess.TranslateError(err)
		}
		if existing == nil {
			return nil, api.ErrNotFound
		}
		roleIds, domainIds := existing.RoleIDs, existing.DomainIDs
		if arguments.RoleIDs != nil {
			roleIds = *arguments.RoleIDs
		}
		if arguments.DomainIDs != nil {
			domainIds = *arguments.DomainIDs
		}
		if err := self.mayCarry(ctx, roleIds, domainIds); err != nil {
			return nil, err
		}
	}
	updated, err := api.ContextTransaction(ctx).UpdateGroup(arguments.GroupID, func(group *models.Group) error {
		if arguments.Name != nil {
			group.Name = strings.TrimSpace(*arguments.Name)
		}
		if arguments.Description != nil {
			group.Description = strings.TrimSpace(*arguments.Description)
		}
		if arguments.IDPGroup != nil {
			group.IDPGroup = strings.TrimSpace(*arguments.IDPGroup)
		}
		if arguments.UserIDs != nil {
			group.UserIDs = *arguments.UserIDs
		}
		if arguments.RoleIDs != nil {
			group.RoleIDs = *arguments.RoleIDs
		}
		if arguments.DomainIDs != nil {
			group.DomainIDs = *arguments.DomainIDs
		}
		return nil
	})
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	log.Noticef("%s changed the group %q", self.OperatorName(ctx), updated.Name)
	return updated, nil
}

type DeleteGroupArguments struct {
	GroupID string `json:"groupId"`
}

func (self *AccountsResolver) DeleteGroup(ctx context.Context, arguments DeleteGroupArguments) error {
	if _, err := graphaccess.RequirePermission(ctx, models.PermissionGroupManage); err != nil {
		return err
	}
	if err := api.ContextTransaction(ctx).DeleteGroup(arguments.GroupID); err != nil {
		return graphaccess.TranslateError(err)
	}
	log.Noticef("%s removed the group %s", self.OperatorName(ctx), arguments.GroupID)
	return nil
}
