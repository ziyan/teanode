package apigraph

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ziyan/teanode/internal/api"
	passwordapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/passwords"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// A change that could not get the locks in time is told to try again, as a
// limit, and not as a failure of the server.
func TestAChangeThatTimedOutOnTheLocksIsToldToTryAgain(test *testing.T) {
	test.Parallel()
	for name, cause := range map[string]error{
		"the locks of a change": db.ErrPasswordsBusy,
		"a row lock after them": errorprefix.Errorf("apigraph: lock a row: %w", &pgconn.PgError{Code: "55P03", Message: "canceling statement due to lock timeout"}),
	} {
		failure := passwordapi.PasswordsFailure(cause)
		if !errors.Is(failure, api.ErrTooManyRequests) || !strings.Contains(failure.Error(), "Passwords is busy") {
			test.Errorf("%s: %v", name, failure)
		}
	}
}
