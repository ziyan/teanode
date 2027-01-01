package apigraph

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/models"
)

type skillShareWorld struct {
	*graphtest.SkillShareWorld
	*avatarWorld
}

func newSkillShareWorld(t *testing.T) *skillShareWorld {
	t.Helper()
	pages := newPageShareWorld(t)
	return &skillShareWorld{avatarWorld: pages.avatarWorld, SkillShareWorld: graphtest.NewSkillShareWorld(t, pages.PageShareWorld, pages.database, pages.graph.settings, "../../../skills/testdata/payments.md")}
}

// Only the owner answers, as a person: not the person it is shared with, not a
// stranger, and not the owner's own agent, whose operations carry the agent as
// the actor. A refused answer leaves the call waiting and runs nothing.
func TestOnlyTheOwnerAsAPersonAnswersACall(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)
	shareId := world.ShareWithBen(t)
	callId := world.WaitingCall(t, shareId)

	for _, user := range []*models.User{world.Ben, world.Cora, world.Eve} {
		if said := world.Refused(t, user, world.Answer(callId, true)); !strings.Contains(strings.ToLower(said), "not found") {
			t.Errorf("%s: a refusal says not found: %q", user.Username, said)
		}
	}
	world.Refused(t, world.Ada, world.Answer("no-such-call", true))

	// Her own agent, through the operations its tools use.
	operations := &agentOperations{
		graph: world.graph, user: world.Ada,
		permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}, {Permission: models.PermissionCircleUse}}),
	}
	for _, isApproved := range []bool{true, false} {
		var answered map[string]any
		err := operations.Execute(context.Background(), world.Answer(callId, isApproved), nil, &answered)
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "not found") {
			t.Errorf("the agent answered (approved %v): %v %v", isApproved, answered, err)
		}
	}
	// It may look, and it may share.
	var listed map[string]any
	if err := operations.Execute(context.Background(), fmt.Sprintf(`query { ListSkillShareCalls(shareId: %q) %s }`, shareId, graphtest.SkillShareCallFields), nil, &listed); err != nil {
		t.Errorf("the agent looks at the calls: %s", err)
	}

	if world.Computer.Ran.Load() != 0 {
		t.Fatalf("a refused answer ran %d commands", world.Computer.Ran.Load())
	}
	calls := world.Call(t, world.Ada, fmt.Sprintf(`query { ListSkillShareCalls(shareId: %q) %s }`, shareId, graphtest.SkillShareCallFields))["ListSkillShareCalls"].([]any)
	if calls[0].(map[string]any)["callState"] != "waiting_for_approval" {
		t.Errorf("the call after the refusals: %v", calls[0])
	}

	// And she does, as herself.
	approved := world.Call(t, world.Ada, world.Answer(callId, true))["AnswerSkillShareCall"].(map[string]any)
	if approved["callState"] != "ran" || approved["answerNote"] != "ok" || world.Computer.Ran.Load() != 1 {
		t.Errorf("the owner's approval: %v (%d commands)", approved, world.Computer.Ran.Load())
	}
	world.Worker.Wait()
}

// Lending money is a person's tap, on the dashboard or in the phone app: an
// agent can drive the owner's command line with their saved sign-in, so a
// command line token, an API token and the agent's own operations are not
// accepted for anything that lets a call through unasked. What only takes
// away, asking every time and lowering what a share allows, is open to all.
func TestLendingMoneyIsOnlyAcceptedFromATap(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)
	limits := func(payment, monthly int, extra string) string {
		return world.ShareQuery(`["pay"]`, world.Ben.ID, fmt.Sprintf(`, paymentLimitMinor: %d, monthlyLimitMinor: %d, currencyCode: "usd"%s`, payment, monthly, extra))
	}
	askEveryTime := world.ShareQuery(`["pay"]`, world.Ben.ID, `, isApprovalRequired: true`)

	// Creating a share with limits: refused to what is not a tap, and nothing
	// is stored.
	for name, credentialKind := range map[string]models.CredentialKind{"a command line token": models.CredentialToken, "no credential": ""} {
		_, failures := world.askWith(t, world.Ada, credentialKind, limits(10000, 40000, ""))
		if said := strings.Join(failures, "; "); !strings.Contains(said, api.TapRequiredPhrase) {
			t.Errorf("%s was not told where to do it: %q", name, said)
		}
	}
	if listed := world.Call(t, world.Ada, `query { ListSkillShares `+graphtest.SkillShareFields+` }`)["ListSkillShares"].([]any); len(listed) != 0 {
		t.Fatalf("a refused request stored a share: %v", listed)
	}

	// The refusal says what is accepted from here, whether or not the tool
	// pays: a share that is not asking every time is made where a person taps.
	_, readOnlyFailures := world.askWith(t, world.Ada, models.CredentialToken, world.ShareQuery(`["spend_requests"]`, world.Ben.ID, ``))
	if said := strings.Join(readOnlyFailures, "; "); !strings.Contains(said, api.TapRequiredPhrase) || !strings.Contains(said, "only with every call asking you") {
		t.Errorf("a share of a tool that pays nothing was not refused in the words of the rule: %q", said)
	}

	// Asking every time takes nothing, from anywhere.
	if data, failures := world.askWith(t, world.Ada, models.CredentialToken, askEveryTime); len(failures) > 0 {
		t.Fatalf("a share that asks every time from a command line token: %v %v", data, failures)
	}
	// Turning that off, with limits, is lending.
	world.askWith(t, world.Ada, models.CredentialToken, limits(10000, 40000, ""))
	if share := world.ShareOf(t); share["isApprovalRequired"] != true {
		t.Errorf("a command line token turned asking every time off: %v", share)
	}
	// The phone app and the dashboard may.
	for _, credentialKind := range []models.CredentialKind{models.CredentialApp, models.CredentialSession} {
		if data, failures := world.askWith(t, world.Ada, credentialKind, limits(10000, 40000, "")); len(failures) > 0 {
			t.Fatalf("%s lent: %v %v", credentialKind, data, failures)
		}
	}
	if share := world.ShareOf(t); share["isApprovalRequired"] != false || share["paymentLimitMinor"].(float64) != 10000 {
		t.Fatalf("the share a tap made: %v", share)
	}

	// Raising is lending: a higher limit, no limit where there was one, a
	// tool that was not shared.
	for name, query := range map[string]string{
		"a higher payment limit": limits(20000, 40000, ""),
		"a higher monthly limit": limits(10000, 90000, ""),
		"no monthly limit":       world.ShareQuery(`["pay"]`, world.Ben.ID, `, paymentLimitMinor: 10000, currencyCode: "usd"`),
		"another tool":           world.ShareQuery(`["pay", "spend_requests"]`, world.Ben.ID, `, paymentLimitMinor: 10000, monthlyLimitMinor: 40000, currencyCode: "usd"`),
	} {
		_, failures := world.askWith(t, world.Ada, models.CredentialToken, query)
		if said := strings.Join(failures, "; "); !strings.Contains(said, api.TapRequiredPhrase) {
			t.Errorf("%s from a command line token: %q", name, said)
		}
	}
	if share := world.ShareOf(t); share["paymentLimitMinor"].(float64) != 10000 || share["monthlyLimitMinor"].(float64) != 40000 || len(share["toolNames"].([]any)) != 1 {
		t.Errorf("a refused request changed the share: %v", share)
	}

	// Lowering takes away, so it is open.
	if data, failures := world.askWith(t, world.Ada, models.CredentialToken, limits(5000, 40000, "")); len(failures) > 0 {
		t.Fatalf("lowering a limit from a command line token: %v %v", data, failures)
	}
	if share := world.ShareOf(t); share["paymentLimitMinor"].(float64) != 5000 {
		t.Errorf("the lowered share: %v", share)
	}
	// And so does asking every time, from the agent's own operations too.
	operations := &agentOperations{
		graph: world.graph, user: world.Ada,
		permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}, {Permission: models.PermissionCircleUse}}),
	}
	var shared map[string]any
	if err := operations.Execute(context.Background(), limits(90000, 90000, ""), nil, &shared); err == nil || !strings.Contains(err.Error(), api.TapRequiredPhrase) {
		t.Errorf("the agent raised the limits: %v %v", shared, err)
	}
	if err := operations.Execute(context.Background(), askEveryTime, nil, &shared); err != nil {
		t.Errorf("the agent shared so that every call asks: %s", err)
	}
	if share := world.ShareOf(t); share["isApprovalRequired"] != true {
		t.Errorf("the share after the agent asked every time: %v", share)
	}
}
