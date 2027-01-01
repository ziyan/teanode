package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/models"
)

// ShareTarget is who a share is for, resolved from what was typed: the
// username of somebody who shares a circle with the caller, or a circle by
// identifier or name. The same answer for an account that does not exist and
// one that shares no circle, since the server answers that way too. A username
// wins over a circle of the same name; a circle name more than one circle has
// is refused with the ids and sizes to choose from, in the words the agent's
// tools use.
func ShareTarget(ctx context.Context, connection *client.Client, typed string) (granteeUserId, granteeCircleId, described string, err error) {
	typed = strings.TrimSpace(typed)
	people, err := client.ListCirclePeople(ctx, connection)
	if err != nil {
		return "", "", "", err
	}
	circles, err := client.ListCircles(ctx, connection)
	if err != nil {
		return "", "", "", err
	}
	shareablePeople := make([]models.ShareablePerson, 0, len(people))
	for _, person := range people {
		shareablePeople = append(shareablePeople, models.ShareablePerson{UserID: person.UserID, Username: person.Username})
	}
	shareableCircles := make([]models.ShareableCircle, 0, len(circles))
	for _, circle := range circles {
		shareableCircles = append(shareableCircles, models.ShareableCircle{ID: circle.ID, Name: circle.Name, MemberCount: len(circle.Members)})
	}
	target, err := models.ResolveShareTarget(typed, shareablePeople, shareableCircles)
	if errors.Is(err, models.ErrNoShareTarget) {
		return "", "", "", fmt.Errorf("%q is neither somebody you share a circle with nor a circle you are in; "+
			"'teanode circle people' and 'teanode circle list' say who and which", typed)
	}
	if err != nil {
		return "", "", "", err
	}
	return target.UserID, target.CircleID, target.Description, nil
}

// CirclePersonNamed is the person the person typed: the username of somebody
// who shares a circle with them.
func CirclePersonNamed(ctx context.Context, connection *client.Client, typed string) (string, string, error) {
	people, err := client.ListCirclePeople(ctx, connection)
	if err != nil {
		return "", "", err
	}
	for _, person := range people {
		if strings.EqualFold(person.Username, typed) {
			return person.UserID, person.Username, nil
		}
	}
	return "", "", fmt.Errorf("%q is not somebody you share a circle with; 'teanode circle people' lists them", typed)
}

// CircleDescription is what a circle is called in a sentence: its name and
// what it is for.
func CircleDescription(circle *client.Circle) string {
	return fmt.Sprintf("%s (%s)", ForTerminal(circle.Name), circle.CircleKind)
}
