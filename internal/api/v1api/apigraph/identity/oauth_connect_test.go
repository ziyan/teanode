package identity_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	identityapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/identity"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/web"
)

func newSignInWorld(t *testing.T) *graphtest.SignInWorld {
	t.Helper()
	return graphtest.NewSignInWorld(t, func(database db.Database, store config.Store, authenticator web.Authenticator, settings *api.Settings) (http.Handler, error) {
		component, err := apigraph.New(database, store, nil, nil, nil, nil, nil, authenticator, nil, settings)
		if err != nil {
			return nil, err
		}
		router := mux.NewRouter()
		return router, component.AddRoutes(router)
	})
}

// A phone app scans a code made where the person is signed in, and gets a
// token for the whole API as them, once.
func TestAnAppConnectsWithACodeAndGetsTheWholeAPI(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	appClient := world.Register(test, "com.example.app:/oauth")
	webClient := world.Register(test, "https://app.example.com/callback")
	code := world.ConnectCode(test)

	exchange := func(clientId string) map[string]any {
		_, answer := world.Post(test, api.PathOAuthToken, url.Values{
			"grant_type": {"urn:teanode:params:oauth:grant-type:connect-code"}, "client_id": {clientId},
			"connect_code": {code}, "device_name": {"a test\u202ephone"},
		})
		return answer
	}

	// A web page cannot use it, and trying does not spend it.
	if answer := exchange(webClient); answer["error"] != "unauthorized_client" {
		test.Errorf("a web program presenting the code was answered %v", answer)
	}
	answer := exchange(appClient)
	token, _ := answer["access_token"].(string)
	if token == "" || answer["scope"] != "api" || answer["refresh_token"] == "" {
		test.Fatalf("the app was answered %v", answer)
	}
	if !world.WorksOnTheAPI(token) {
		test.Error("the connected token is not taken by the API")
	}
	if again := exchange(appClient); again["error"] != "invalid_grant" {
		test.Errorf("the same code was accepted twice: %v", again)
	}
}

// A code would travel in clear over plain http, so it is made only over https
// or on the server's own machine.
func TestNoCodeIsMadeOverPlainHTTP(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	world.Host = "mail.example.com"
	if _, errors := world.Ask(test, `mutation { CreateOAuthConnectCode { connectLink } }`); len(errors) == 0 {
		test.Error("a code was made for a dashboard reached over plain http")
	}
}

// The consent page grants the agent tools to a program that names no
// resource, whatever it registered as: a page anybody can send a link to is
// where phishing aims. An app approved there gets the agent tools, which
// GraphQL refuses. (An installed app that names the API is the one exception;
// see TestAnInstalledAppNamingTheAPISignsInToTheWholeAccount.)
func TestTheConsentPageNeverGrantsTheWholeAPI(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	appClient := world.Register(test, "com.example.app:/oauth")
	const challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	data, errors := world.Ask(test, `mutation { ApproveOAuthAuthorization(clientId: "`+appClient+`", redirectUri: "com.example.app:/oauth", codeChallenge: "`+challenge+`") { redirectUrl } }`)
	if len(errors) > 0 {
		test.Fatalf("ApproveOAuthAuthorization: %v", errors)
	}
	approved, _ := data["ApproveOAuthAuthorization"].(map[string]any)
	redirect, _ := url.Parse(approved["redirectUrl"].(string))
	_, answer := world.Post(test, api.PathOAuthToken, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {appClient}, "redirect_uri": {"com.example.app:/oauth"},
		"code": {redirect.Query().Get("code")}, "code_verifier": {"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"},
	})
	token, _ := answer["access_token"].(string)
	if token == "" || answer["scope"] != "mcp" {
		test.Fatalf("the app's consent was answered %v", answer)
	}
	if world.WorksOnTheAPI(token) {
		test.Error("a token from the consent page was taken by the whole API")
	}
}

// An app installed on a device that names the API signs in to the whole
// account through the consent page, as a connect code would sign it in, and
// a program on the web asking the same is refused before anybody is asked.
// docs/decisions/20261011-an-installed-app-may-sign-in-with-a-password.md
func TestAnInstalledAppNamingTheAPISignsInToTheWholeAccount(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	appClient := world.Register(test, "com.example.app:/oauth")
	const challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	resource := "https://" + world.Host + api.Prefix
	read, errors := world.Ask(test, `query { ReadOAuthAuthorizationRequest(clientId: "`+appClient+`", redirectUri: "com.example.app:/oauth", resource: "`+resource+`") { isWholeAccount } }`)
	if len(errors) > 0 || read["ReadOAuthAuthorizationRequest"].(map[string]any)["isWholeAccount"] != true {
		test.Fatalf("the page must say it is the whole account: %v %v", read, errors)
	}
	data, errors := world.Ask(test, `mutation { ApproveOAuthAuthorization(clientId: "`+appClient+`", redirectUri: "com.example.app:/oauth", codeChallenge: "`+challenge+`", resource: "`+resource+`") { redirectUrl } }`)
	if len(errors) > 0 {
		test.Fatalf("ApproveOAuthAuthorization: %v", errors)
	}
	approved, _ := data["ApproveOAuthAuthorization"].(map[string]any)
	redirect, _ := url.Parse(approved["redirectUrl"].(string))
	if redirect.Scheme != "com.example.app" {
		test.Fatalf("the approval must return to the app on this device, not %q", redirect)
	}
	_, answer := world.Post(test, api.PathOAuthToken, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {appClient}, "redirect_uri": {"com.example.app:/oauth"},
		"code": {redirect.Query().Get("code")}, "code_verifier": {"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"},
	})
	token, _ := answer["access_token"].(string)
	if token == "" || answer["scope"] != "api" || !world.WorksOnTheAPI(token) {
		test.Fatalf("the app's sign-in was answered %v", answer)
	}

	webClient := world.Register(test, "https://harness.example.com/callback")
	if _, errors := world.Ask(test, `mutation { ApproveOAuthAuthorization(clientId: "`+webClient+`", redirectUri: "https://harness.example.com/callback", codeChallenge: "`+challenge+`", resource: "`+resource+`") { redirectUrl } }`); len(errors) == 0 {
		test.Error("a program on the web was given the whole account")
	}
}

// An operator signed in as somebody cannot sign an app in to that person's
// whole account: the app would go on as them after the impersonation ended.
func TestAnImpersonatorCannotSignAnAppIn(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
		operator, err := tx.CreateUser(&models.User{Username: "an-operator"})
		if err != nil {
			test.Fatalf("CreateUser: %s", err)
		}
		role, err := tx.CreateRole(&models.Role{Name: "operator role", Permissions: models.Permissions()})
		if err != nil {
			test.Fatalf("CreateRole: %s", err)
		}
		if _, err := tx.CreateGroup(&models.Group{Name: "operator group", UserIDs: []string{operator.ID}, RoleIDs: []string{role.ID}}); err != nil {
			test.Fatalf("CreateGroup: %s", err)
		}
	})
	appClient := world.Register(test, "com.example.app:/oauth")
	resource := "https://" + world.Host + api.Prefix
	query := `mutation { ApproveOAuthAuthorization(clientId: "` + appClient + `", redirectUri: "com.example.app:/oauth", codeChallenge: "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", resource: "` + resource + `") { redirectUrl } }`
	body, _ := json.Marshal(graphtest.GraphRequest{Query: query})
	request := httptest.NewRequest(http.MethodPost, api.PathGraphQL, strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(api.AuthenticatedUsernameHeader, world.Person.Username)
	request.Header.Set(api.ImpersonatorUsernameHeader, "an-operator")
	request.Host = world.Host
	response := httptest.NewRecorder()
	world.Graph.ServeHTTP(response, request)
	if !strings.Contains(response.Body.String(), "signed in by the person themselves") {
		test.Fatalf("an impersonator signed an app in: %s", response.Body.String())
	}
}

// The phone app's token is marked as the app's only when its sign-in was made
// where a person was tapping. A connect code or a consent that a command line
// token made could have been made, and used, by a program on the person's
// computer, which would then hold what is taken for a tap: it still gets a
// token that works, but not one that approves a call or lends money. A renewal
// is the same sign-in, so it keeps the kind.
func TestOnlyASignInMadeAtATapGivesTheAppItsMark(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	appClient := world.Register(test, identityapi.TeaNodeAppRedirectAddress)
	const challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	resource := "https://" + world.Host + api.Prefix

	connect := func(credentialKind models.CredentialKind) map[string]any {
		_, answer := world.Post(test, api.PathOAuthToken, url.Values{
			"grant_type": {"urn:teanode:params:oauth:grant-type:connect-code"}, "client_id": {appClient},
			"connect_code": {world.ConnectCodeWith(test, credentialKind)}, "device_name": {"a test phone"},
		})
		return answer
	}
	consent := func(credentialKind models.CredentialKind) map[string]any {
		data, failures := world.AskWith(test, credentialKind, `mutation { ApproveOAuthAuthorization(clientId: "`+appClient+`", redirectUri: "`+identityapi.TeaNodeAppRedirectAddress+`", codeChallenge: "`+challenge+`", resource: "`+resource+`") { redirectUrl } }`)
		if len(failures) > 0 {
			test.Fatalf("ApproveOAuthAuthorization: %v", failures)
		}
		redirect, _ := url.Parse(data["ApproveOAuthAuthorization"].(map[string]any)["redirectUrl"].(string))
		_, answer := world.Post(test, api.PathOAuthToken, url.Values{
			"grant_type": {"authorization_code"}, "client_id": {appClient}, "redirect_uri": {identityapi.TeaNodeAppRedirectAddress},
			"code": {redirect.Query().Get("code")}, "code_verifier": {"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"},
		})
		return answer
	}
	for name, test2 := range map[string]struct {
		signIn   func(models.CredentialKind) map[string]any
		made     models.CredentialKind
		expected models.CredentialKind
	}{
		"a code made on the dashboard":       {connect, models.CredentialSession, models.CredentialApp},
		"a code made in the app":             {connect, models.CredentialApp, models.CredentialApp},
		"a code made with a command line":    {connect, models.CredentialToken, models.CredentialToken},
		"a code made with no credential":     {connect, "", models.CredentialToken},
		"a consent given on the dashboard":   {consent, models.CredentialSession, models.CredentialApp},
		"a consent made with a command line": {consent, models.CredentialToken, models.CredentialToken},
	} {
		answer := test2.signIn(test2.made)
		token, _ := answer["access_token"].(string)
		if token == "" || !world.WorksOnTheAPI(token) {
			test.Errorf("%s: the sign-in was answered %v", name, answer)
			continue
		}
		if got := world.CredentialOf(token); got != test2.expected {
			test.Errorf("%s: the token signs in as %q, expected %q", name, got, test2.expected)
		}
		_, renewed := world.Post(test, api.PathOAuthToken, url.Values{
			"grant_type": {"refresh_token"}, "client_id": {appClient}, "refresh_token": {answer["refresh_token"].(string)},
		})
		renewedToken, _ := renewed["access_token"].(string)
		if got := world.CredentialOf(renewedToken); renewedToken == "" || got != test2.expected {
			test.Errorf("%s: the renewal signs in as %q, expected %q (%v)", name, got, test2.expected, renewed)
		}
	}
}

// Any app can register an address of its own and ask for the API, and is then
// signed in as the whole account. Only the TeaNode app's own sign-in is taken
// as a person's tap: another app's token works, but approves nothing that
// needs a tap, though the person approved it on the dashboard.
func TestAnotherAppsConsentIsNotAPersonsTap(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	const challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	resource := "https://" + world.Host + api.Prefix
	for name, redirect := range map[string]string{
		"an app of another scheme":                "com.example.app:/oauth",
		"the TeaNode scheme with another path":    "com.teanode.app:/other",
		"another scheme that starts the same way": "com.teanode.app.evil:/oauth",
	} {
		appClient := world.Register(test, redirect)
		data, failures := world.AskWith(test, models.CredentialSession, `mutation { ApproveOAuthAuthorization(clientId: "`+appClient+`", redirectUri: "`+redirect+`", codeChallenge: "`+challenge+`", resource: "`+resource+`") { redirectUrl } }`)
		if len(failures) > 0 {
			test.Fatalf("%s: ApproveOAuthAuthorization: %v", name, failures)
		}
		approved, _ := url.Parse(data["ApproveOAuthAuthorization"].(map[string]any)["redirectUrl"].(string))
		_, answer := world.Post(test, api.PathOAuthToken, url.Values{
			"grant_type": {"authorization_code"}, "client_id": {appClient}, "redirect_uri": {redirect},
			"code": {approved.Query().Get("code")}, "code_verifier": {"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"},
		})
		token, _ := answer["access_token"].(string)
		if token == "" || !world.WorksOnTheAPI(token) {
			test.Errorf("%s: the sign-in was answered %v", name, answer)
			continue
		}
		if got := world.CredentialOf(token); got != models.CredentialToken {
			test.Errorf("%s: the token signs in as %q, expected %q", name, got, models.CredentialToken)
		}
		_, renewed := world.Post(test, api.PathOAuthToken, url.Values{
			"grant_type": {"refresh_token"}, "client_id": {appClient}, "refresh_token": {answer["refresh_token"].(string)},
		})
		if got := world.CredentialOf(renewed["access_token"].(string)); got != models.CredentialToken {
			test.Errorf("%s: the renewal signs in as %q, expected %q", name, got, models.CredentialToken)
		}
	}
}

func TestOnlyTheTeaNodeAppsAddressIsTheTeaNodeApp(test *testing.T) {
	test.Parallel()
	for redirects, expected := range map[string]bool{
		"com.teanode.app:/oauth":                              true,
		"com.example.app:/oauth":                              false,
		"com.teanode.app:/oauth,https://harness.example.com/": false,
		"com.teanode.app:/oauth,com.example.app:/oauth":       false,
		"": false,
	} {
		client := &models.OAuthClient{}
		if redirects != "" {
			client.RedirectURIs = strings.Split(redirects, ",")
		}
		if got := identityapi.IsTeaNodeApp(client); got != expected {
			test.Errorf("%q: isTeaNodeApp = %v, expected %v", redirects, got, expected)
		}
	}
}

// A connect code made at a tap carries the app mark, but only the TeaNode app
// is given it. Another app that registered a private-use address of its own
// can collect a code and gets an ordinary token, and a renewal does not add
// the mark either.
func TestOnlyTheTeaNodeAppCollectsTheAppMarkWithAConnectCode(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	for name, redirect := range map[string]string{
		"the TeaNode app":                         identityapi.TeaNodeAppRedirectAddress,
		"an app of another scheme":                "com.example.app:/oauth",
		"another scheme that starts the same way": "com.teanode.app.evil:/oauth",
	} {
		expected := models.CredentialToken
		if redirect == identityapi.TeaNodeAppRedirectAddress {
			expected = models.CredentialApp
		}
		appClient := world.Register(test, redirect)
		_, answer := world.Post(test, api.PathOAuthToken, url.Values{
			"grant_type": {"urn:teanode:params:oauth:grant-type:connect-code"}, "client_id": {appClient},
			"connect_code": {world.ConnectCode(test)}, "device_name": {"a test phone"},
		})
		token, _ := answer["access_token"].(string)
		if token == "" || !world.WorksOnTheAPI(token) {
			test.Errorf("%s: the sign-in was answered %v", name, answer)
			continue
		}
		if got := world.CredentialOf(token); got != expected {
			test.Errorf("%s: the token signs in as %q, expected %q", name, got, expected)
		}
		_, renewed := world.Post(test, api.PathOAuthToken, url.Values{
			"grant_type": {"refresh_token"}, "client_id": {appClient}, "refresh_token": {answer["refresh_token"].(string)},
		})
		renewedToken, _ := renewed["access_token"].(string)
		if got := world.CredentialOf(renewedToken); renewedToken == "" || got != expected {
			test.Errorf("%s: the renewal signs in as %q, expected %q (%v)", name, got, expected, renewed)
		}
	}
}

// A token that carries the app mark for a client that is not the TeaNode app
// (one made before the mark was tied to the client, or by a client whose
// addresses were edited) loses the mark when it is renewed.
func TestARenewalDropsTheAppMarkOfAClientThatIsNotTheTeaNodeApp(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	otherClient := world.Register(test, "com.example.app:/oauth")
	_, value, refresh, err := world.Authenticator.IssueAuthorizedToken(world.Person.ID, "a test app", otherClient, "", models.ClientKindApp, time.Hour)
	if err != nil {
		test.Fatalf("IssueAuthorizedToken: %s", err)
	}
	if got := world.CredentialOf(value); got != models.CredentialApp {
		test.Fatalf("the token set up for the test signs in as %q, expected %q", got, models.CredentialApp)
	}
	_, renewed := world.Post(test, api.PathOAuthToken, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {otherClient}, "refresh_token": {refresh},
	})
	renewedToken, _ := renewed["access_token"].(string)
	if got := world.CredentialOf(renewedToken); renewedToken == "" || got != models.CredentialToken {
		test.Errorf("the renewal signs in as %q, expected %q (%v)", got, models.CredentialToken, renewed)
	}
}

// The consent page asks the reader to approve only a sign-in they just started
// in the TeaNode app, and only for the TeaNode app: the server says which
// program that is.
func TestTheConsentRequestSaysWhichProgramIsTheTeaNodeApp(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	resource := "https://" + world.Host + api.Prefix
	for name, redirect := range map[string]string{
		"the TeaNode app":          identityapi.TeaNodeAppRedirectAddress,
		"an app of another scheme": "com.example.app:/oauth",
	} {
		appClient := world.Register(test, redirect)
		data, failures := world.Ask(test, `query { ReadOAuthAuthorizationRequest(clientId: "`+appClient+`", redirectUri: "`+redirect+`", resource: "`+resource+`") { isWholeAccount isTeaNodeApp } }`)
		if len(failures) > 0 {
			test.Fatalf("%s: ReadOAuthAuthorizationRequest: %v", name, failures)
		}
		read, _ := data["ReadOAuthAuthorizationRequest"].(map[string]any)
		if read["isWholeAccount"] != true || read["isTeaNodeApp"] != (redirect == identityapi.TeaNodeAppRedirectAddress) {
			test.Errorf("%s: the request says %v", name, read)
		}
	}
}
