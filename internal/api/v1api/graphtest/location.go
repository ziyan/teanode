package graphtest

import (
	"fmt"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/place"
)

func GrantLocation(t *testing.T, database db.Database, users ...*models.User) {
	t.Helper()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		role, err := tx.CreateRole(&models.Role{Name: "location role", Permissions: []models.Permission{models.PermissionLocationUse}})
		if err != nil {
			t.Fatalf("CreateRole: %s", err)
		}
		for _, user := range users {
			if _, err := tx.CreateGroup(&models.Group{Name: user.Username + " location group", UserIDs: []string{user.ID}, RoleIDs: []string{role.ID}}); err != nil {
				t.Fatalf("CreateGroup: %s", err)
			}
		}
	})
}

// Ago formats a past time for a query.
func Ago(duration time.Duration) string {
	return time.Now().Add(-duration).UTC().Format(time.RFC3339)
}

func PointInput(latitude, longitude float64, measuredAt string) string {
	return fmt.Sprintf(`{latitudeDegrees: %v, longitudeDegrees: %v, accuracyMeters: 10, measuredAt: %q}`, latitude, longitude, measuredAt)
}

func VisitInput(key string, latitude, longitude float64, arrivedAt, departedAt string) string {
	fields := fmt.Sprintf(`clientVisitKey: %q, latitudeDegrees: %v, longitudeDegrees: %v, accuracyMeters: 20, visitSource: "visit"`, key, latitude, longitude)
	if arrivedAt != "" {
		fields += fmt.Sprintf(`, arrivedAt: %q`, arrivedAt)
	}
	if departedAt != "" {
		fields += fmt.Sprintf(`, departedAt: %q`, departedAt)
	}
	return "{" + fields + "}"
}

const VisitFieldsForTest = `id arrivedAt departedAt durationSeconds accuracyMeters visitSource place { id placeName placeLabel isNamedByPerson }`

func TestPlaceProviderFor(configuration *config.Configuration) (place.Provider, error) {
	return place.NewProviderForTests(configuration.Places, place.UserAgent(configuration))
}
