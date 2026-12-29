package apigraph

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// askWithToken sends GraphQL with a bearer token, the way the app does, and
// returns the data and the error messages.
func (self *signInWorld) askWithToken(t *testing.T, token, query string) (map[string]any, []string) {
	t.Helper()
	body, _ := json.Marshal(graphRequest{Query: query})
	request := httptest.NewRequest(http.MethodPost, api.PathGraphQL, strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set(api.AuthenticatedUsernameHeader, self.person.Username)
	request.Host = self.host
	response := httptest.NewRecorder()
	self.graph.graphView(response, request)
	var outcome struct {
		Data   map[string]any `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(response.Body.Bytes(), &outcome)
	var messages []string
	for _, failure := range outcome.Errors {
		messages = append(messages, failure.Message)
	}
	return outcome.Data, messages
}

// giveAnAgent lets the person use an agent, which phones belong to.
func (self *signInWorld) giveAnAgent(t *testing.T) {
	t.Helper()
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		role, err := tx.CreateRole(&models.Role{Name: "phone test role", Permissions: []models.Permission{models.PermissionAgentUse}})
		if err != nil {
			t.Fatalf("CreateRole: %s", err)
		}
		if _, err := tx.CreateGroup(&models.Group{Name: "phone test group", UserIDs: []string{self.person.ID}, RoleIDs: []string{role.ID}}); err != nil {
			t.Fatalf("CreateGroup: %s", err)
		}
		if _, err := tx.CreateAgent(&models.Agent{UserID: self.person.ID, Enabled: true}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
	})
}

// giveAChatOnly lets the person use circles and not the agent, whose row is
// switched off: a person who is among people on a server with no model.
func (self *signInWorld) giveAChatOnly(t *testing.T) {
	t.Helper()
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		role, err := tx.CreateRole(&models.Role{Name: "chat only test role", Permissions: []models.Permission{models.PermissionCircleUse}})
		if err != nil {
			t.Fatalf("CreateRole: %s", err)
		}
		if _, err := tx.CreateGroup(&models.Group{Name: "chat only test group", UserIDs: []string{self.person.ID}, RoleIDs: []string{role.ID}}); err != nil {
			t.Fatalf("CreateGroup: %s", err)
		}
		if _, err := tx.CreateAgent(&models.Agent{UserID: self.person.ID, Enabled: false}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
	})
}

// A person who only chats, on a server with no agent worker, registers their
// phone like any other: it is how a chat reaches them when they are not
// looking, and it needs no model.
func TestAPersonWhoOnlyChatsRegistersAPhoneWithNoAgentWorker(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	world.giveAChatOnly(test)
	world.graph.settings.Agent = nil
	appClient := world.register(test, "com.example.app:/oauth")
	_, answer := world.post(test, api.PathOAuthToken, url.Values{
		"grant_type": {"urn:teanode:params:oauth:grant-type:connect-code"}, "client_id": {appClient},
		"connect_code": {world.connectCode(test)}, "device_name": {"A test phone"},
	})
	appToken, _ := answer["access_token"].(string)
	if appToken == "" {
		test.Fatalf("the app could not connect: %v", answer)
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	register := `mutation { RegisterAgentPhone(phoneName: "A test phone", phoneModel: "iPhone17,1", pushRegistration: "sealed:a-registration", payloadKey: "` + base64.StdEncoding.EncodeToString(key) + `") { id canBeNotified } }`
	data, errors := world.askWithToken(test, appToken, register)
	if len(errors) > 0 {
		test.Fatalf("RegisterAgentPhone with no worker: %v", errors)
	}
	if phone, _ := data["RegisterAgentPhone"].(map[string]any); phone["canBeNotified"] != true {
		test.Errorf("the phone registered as %v", phone)
	}
	data, errors = world.ask(test, `{ ListAgentPhones { phones { id } } }`)
	if list, _ := data["ListAgentPhones"].(map[string]any); len(errors) > 0 || len(list["phones"].([]any)) != 1 {
		test.Errorf("the phones are %v, %v", data, errors)
	}
}

// A phone is registered by the app with the token it connected with, and
// nothing else: not a browser, not a token somebody made by hand. Removing
// it signs it out, however many times the app has renewed its token since.
func TestOnlyAConnectedAppRegistersAPhoneAndRemovingItSignsItOut(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	world.giveAnAgent(test)
	appClient := world.register(test, "com.example.app:/oauth")
	_, answer := world.post(test, api.PathOAuthToken, url.Values{
		"grant_type": {"urn:teanode:params:oauth:grant-type:connect-code"}, "client_id": {appClient},
		"connect_code": {world.connectCode(test)}, "device_name": {"A test phone"},
	})
	appToken, _ := answer["access_token"].(string)
	if appToken == "" {
		test.Fatalf("the app could not connect: %v", answer)
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	register := `mutation { RegisterAgentPhone(phoneName: "A test` + "\u202e" + `phone", phoneModel: "iPhone17,1", pushRegistration: "sealed:a-registration", payloadKey: "` + base64.StdEncoding.EncodeToString(key) + `") { id phoneName canBeNotified } }`

	if _, errors := world.ask(test, register); len(errors) == 0 {
		test.Error("a browser registered a phone")
	}
	data, errors := world.askWithToken(test, appToken, register)
	if len(errors) > 0 {
		test.Fatalf("RegisterAgentPhone: %v", errors)
	}
	phone, _ := data["RegisterAgentPhone"].(map[string]any)
	if phone["phoneName"] != "A testphone" || phone["canBeNotified"] != true {
		test.Errorf("the phone registered as %v", phone)
	}
	// The app renews its token, and registers again with the new one, as it
	// does each time it starts: still one phone.
	_, renewed := world.post(test, api.PathOAuthToken, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {appClient}, "refresh_token": {answer["refresh_token"].(string)},
	})
	appToken, _ = renewed["access_token"].(string)
	if appToken == "" {
		test.Fatalf("the app could not renew its token: %v", renewed)
	}
	if _, errors := world.askWithToken(test, appToken, register); len(errors) > 0 {
		test.Fatalf("registering again: %v", errors)
	}
	data, _ = world.ask(test, `{ ListAgentPhones { phones { id phoneModel phonePlatform phoneModelName } isPushEnabled } }`)
	list, _ := data["ListAgentPhones"].(map[string]any)
	phones, _ := list["phones"].([]any)
	if len(phones) != 1 {
		test.Fatalf("the person has %d phones, not one", len(phones))
	}
	// The identifier stays as the app sent it, and the name beside it is
	// what people call that phone.
	listed, _ := phones[0].(map[string]any)
	if listed["phoneModel"] != "iPhone17,1" || listed["phoneModelName"] != "iPhone 16 Pro" {
		test.Errorf("the phone's model reads %v", listed)
	}
	// An app that does not say what it runs on is the iPhone app, the only
	// one there was.
	if listed["phonePlatform"] != "ios" {
		test.Errorf("a phone that said nothing of its platform is %v", listed["phonePlatform"])
	}

	if _, errors := world.ask(test, `mutation { UpdateAgentPhone(phoneId: "`+phone["id"].(string)+`", notificationKinds: ["approval", "nonsense"]) { id } }`); len(errors) == 0 {
		test.Error("a kind of notification that does not exist was accepted")
	}
	if _, errors := world.ask(test, `mutation { RemoveAgentPhone(phoneId: "`+phone["id"].(string)+`") }`); len(errors) > 0 {
		test.Fatalf("RemoveAgentPhone: %v", errors)
	}
	if world.worksOnTheAPI(appToken) {
		test.Error("a removed phone's renewed token still works")
	}
}

// The Android app says what it runs on when it registers, and the platform is
// listed beside the phone; a platform that does not exist is refused, and the
// app registering again keeps it.
func TestAnAndroidPhoneRegistersWithItsPlatform(test *testing.T) {
	test.Parallel()
	world := newSignInWorld(test)
	world.giveAnAgent(test)
	appClient := world.register(test, "com.example.app:/oauth")
	_, answer := world.post(test, api.PathOAuthToken, url.Values{
		"grant_type": {"urn:teanode:params:oauth:grant-type:connect-code"}, "client_id": {appClient},
		"connect_code": {world.connectCode(test)}, "device_name": {"A test phone"},
	})
	appToken, _ := answer["access_token"].(string)
	if appToken == "" {
		test.Fatalf("the app could not connect: %v", answer)
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	register := func(platform string) string {
		return `mutation { RegisterAgentPhone(phoneName: "Pixel", phoneModel: "Pixel 9", phonePlatform: "` + platform + `", pushRegistration: "sealed:a-registration", payloadKey: "` +
			base64.StdEncoding.EncodeToString(key) + `") { id phonePlatform phoneModelName } }`
	}
	if _, errors := world.askWithToken(test, appToken, register("windows")); len(errors) == 0 {
		test.Error("a platform that does not exist was accepted")
	}
	for range 2 {
		data, errors := world.askWithToken(test, appToken, register("android"))
		if len(errors) > 0 {
			test.Fatalf("RegisterAgentPhone: %v", errors)
		}
		if phone, _ := data["RegisterAgentPhone"].(map[string]any); phone["phonePlatform"] != "android" || phone["phoneModelName"] != "Pixel 9" {
			test.Errorf("the phone registered as %v", phone)
		}
	}
	data, errors := world.ask(test, `{ ListAgentPhones { phones { phonePlatform } } }`)
	if len(errors) > 0 {
		test.Fatalf("ListAgentPhones: %v", errors)
	}
	phones, _ := data["ListAgentPhones"].(map[string]any)["phones"].([]any)
	if len(phones) != 1 || phones[0].(map[string]any)["phonePlatform"] != "android" {
		test.Errorf("the phones are %v", phones)
	}
}
