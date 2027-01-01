package computers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"

	agentpackage "github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// The Browser page's socket opens for the person, signed in, from a page
// of this server, and is told how their browser stands. A page of another
// site, one not signed in, and an operator signed in as the person are
// refused.
func TestTheTabViewerSocketOpensOnlyForThePersonFromThisServer(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		person, err := tx.CreateUser(&models.User{Username: "watcher", Name: "Example Watcher"})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		graphtest.GrantPermissions(t, tx, person, models.PermissionAgentUse)
		if _, err := tx.CreateAgent(&models.Agent{UserID: person.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
	})
	configuration := config.Default()
	configuration.Agent.Enabled = true
	store := config.NewMemoryStore(configuration)
	worker := agentpackage.New(&agentpackage.Settings{
		Database: database, Configuration: func() *config.Configuration { return store.Current() }, Instance: "test", Tick: time.Hour,
	})
	component, err := apigraph.New(database, store, nil, nil, nil, nil, nil, nil, nil, &api.Settings{Agent: worker})
	if err != nil {
		t.Fatal(err)
	}
	router := mux.NewRouter()
	if err := component.AddRoutes(router); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		// What the authentication middleware does for a session cookie,
		// and for an operator signed in as somebody.
		if request.Header.Get("X-Test-Signed-In") != "" {
			request.Header.Set(api.AuthenticatedUsernameHeader, "watcher")
		}
		if request.Header.Get("X-Test-Impersonating") != "" {
			request.Header.Set(api.ImpersonatorUsernameHeader, "operator")
		}
		request.URL.Path = api.PathAgentTabView
		router.ServeHTTP(writer, request)
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")

	// open says hello as a page would and is the first thing it is told.
	open := func(origin string, isSignedIn, isImpersonating bool) map[string]any {
		t.Helper()
		header := http.Header{}
		if origin != "" {
			header.Set("Origin", origin)
		}
		if isSignedIn {
			header.Set("X-Test-Signed-In", "yes")
		}
		if isImpersonating {
			header.Set("X-Test-Impersonating", "yes")
		}
		connection, _, err := websocket.DefaultDialer.Dial("ws://"+host, header)
		if err != nil {
			t.Fatalf("Dial: %s", err)
		}
		defer func() { _ = connection.Close() }()
		if err := connection.WriteJSON(map[string]any{"type": "hello"}); err != nil {
			t.Fatalf("hello: %s", err)
		}
		_ = connection.SetReadDeadline(time.Now().Add(5 * time.Second))
		var said map[string]any
		if err := connection.ReadJSON(&said); err != nil {
			t.Fatalf("read: %s", err)
		}
		return said
	}

	if said := open("http://"+host, true, false); said["type"] != "state" || said["isConnected"] != false || said["controller"] != "agent" {
		t.Fatalf("the person's own page was told %v", said)
	}
	if said := open("https://elsewhere.example", true, false); said["type"] != "refused" {
		t.Fatalf("a page of another site was told %v", said)
	}
	if said := open("", true, false); said["type"] != "refused" {
		t.Fatalf("a socket with no page behind it was told %v", said)
	}
	if said := open("http://"+host, false, false); said["type"] != "refused" {
		t.Fatalf("a page not signed in was told %v", said)
	}
	if said := open("http://"+host, true, true); said["type"] != "refused" || !strings.Contains(said["reason"].(string), "operator") {
		t.Fatalf("an operator signed in as the person was told %v", said)
	}
}
