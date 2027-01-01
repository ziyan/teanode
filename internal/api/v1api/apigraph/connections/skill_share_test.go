package connections_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	connectionsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/connections"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/skills"
)

type skillShareWorld struct {
	*graphtest.SkillShareWorld
	client graphtest.Client
}

func newSkillShareWorld(t *testing.T) *skillShareWorld {
	t.Helper()
	server := graphtest.NewServer(t)
	settings := &api.Settings{}
	component, err := apigraph.New(server.Database, server.Config, server.Files, nil, nil, nil, nil, server.Authenticator, nil, settings)
	if err != nil {
		t.Fatal(err)
	}
	router := mux.NewRouter()
	if err := component.AddRoutes(router); err != nil {
		t.Fatal(err)
	}
	client := graphtest.Client{Handler: router}
	pages := graphtest.NewPageShareWorld(t, server.Database, func(t *testing.T, user *models.User, query string) (map[string]any, []string) {
		return client.CallWith(t, user, query, nil)
	})
	return &skillShareWorld{SkillShareWorld: graphtest.NewSkillShareWorld(t, pages, server.Database, settings, "../../../../skills/testdata/payments.md"), client: client}
}

func (self *skillShareWorld) askWith(t *testing.T, user *models.User, credentialKind models.CredentialKind, query string) (map[string]any, []string) {
	t.Helper()
	return self.client.CallWithCredential(t, user, credentialKind, query, nil)
}

// Who may share: a person who can use their agent and circles, with someone
// they share a circle with, of a skill that is installed, naming tools it
// declares, bounded when a tool pays. Every refusal that is about who answers
// not found.
func TestOnlyTheOwnerSharesASkillWithinACircle(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)

	for name, query := range map[string]string{
		"somebody in no circle with her": world.ShareQuery(`["pay"]`, world.Cora.ID, `, isApprovalRequired: true`),
		"nobody":                         world.ShareQuery(`["pay"]`, "nobody-has-this-id", `, isApprovalRequired: true`),
		"a skill that is not installed":  strings.Replace(world.ShareQuery(`["pay"]`, world.Ben.ID, `, isApprovalRequired: true`), `"payments"`, `"nothing"`, 1),
	} {
		if said := world.Refused(t, world.Ada, query); !strings.Contains(strings.ToLower(said), "not found") {
			t.Errorf("%s: a refusal says not found: %q", name, said)
		}
	}
	// Someone who cannot use circles cannot share at all.
	world.Refused(t, world.Eve, world.ShareQuery(`["pay"]`, world.Ben.ID, `, isApprovalRequired: true`))

	// What is wrong with the request is said.
	for name, test := range map[string]struct{ query, expected string }{
		"a tool that pays with no bound":          {world.ShareQuery(`["pay"]`, world.Ben.ID, ``), "limit"},
		"a tool the skill lacks":                  {world.ShareQuery(`["wire"]`, world.Ben.ID, `, isApprovalRequired: true`), "wire"},
		"no tools":                                {world.ShareQuery(`[]`, world.Ben.ID, `, isApprovalRequired: true`), "which"},
		"a limit with no currency":                {world.ShareQuery(`["pay"]`, world.Ben.ID, `, paymentLimitMinor: 500`), "currency"},
		"a currency that is not one":              {world.ShareQuery(`["pay"]`, world.Ben.ID, `, paymentLimitMinor: 500, currencyCode: "dollars"`), "three letters"},
		"a limit of nothing":                      {world.ShareQuery(`["pay"]`, world.Ben.ID, `, paymentLimitMinor: 0, currencyCode: "usd"`), "above zero"},
		"a payment limit above the monthly limit": {world.ShareQuery(`["pay"]`, world.Ben.ID, `, paymentLimitMinor: 50000, monthlyLimitMinor: 10000, currencyCode: "usd"`), skills.PaymentLimitAboveMonthlyWords},
	} {
		if said := world.Refused(t, world.Ada, test.query); !strings.Contains(strings.ToLower(said), test.expected) {
			t.Errorf("%s: %q does not mention %q", name, said, test.expected)
		}
	}

	data := world.Call(t, world.Ada, world.ShareQuery(`["pay"]`, world.Ben.ID, `, paymentLimitMinor: 10000, monthlyLimitMinor: 40000, currencyCode: "USD"`))
	share := data["ShareSkill"].(map[string]any)
	if share["granteeUsername"] != world.Ben.Username || share["paymentLimitMinor"].(float64) != 10000 || share["currencyCode"] != "usd" ||
		share["isOwnedByCaller"] != true || share["isApprovalRequired"] != false {
		t.Errorf("the share: %v", share)
	}

	// Sharing again changes the terms of the same share.
	again := world.Call(t, world.Ada, world.ShareQuery(`["pay", "spend_requests"]`, world.Ben.ID, `, isApprovalRequired: true`))["ShareSkill"].(map[string]any)
	if again["id"] != share["id"] || len(again["toolNames"].([]any)) != 2 || again["isApprovalRequired"] != true {
		t.Errorf("sharing again: %v", again)
	}
	// A skill taken off the server cannot be shared.
	dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
		if _, err := tx.PutAgentSkill(&models.AgentSkill{Name: "payments", Version: "1", Description: "x", Content: "---\nname: payments\n", Enabled: false}); err != nil {
			t.Fatal(err)
		}
	})
	world.Refused(t, world.Ada, world.ShareQuery(`["pay"]`, world.Ben.ID, `, isApprovalRequired: true`))
}

// The owner lists the shares she made and ben the ones made to him; nobody else
// sees either, nor the calls; only the owner takes one back.
func TestSkillSharesAndTheirCallsAreSeenByTheTwoPeopleAndNoOneElse(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)
	shareId := world.ShareWithBen(t)
	callId := world.WaitingCall(t, shareId)

	for user, expectOwned := range map[*models.User]bool{world.Ada: true, world.Ben: false} {
		listed := world.Call(t, user, `query { ListSkillShares `+graphtest.SkillShareFields+` }`)["ListSkillShares"].([]any)
		if len(listed) != 1 || listed[0].(map[string]any)["isOwnedByCaller"] != expectOwned || listed[0].(map[string]any)["waitingCallCount"].(float64) != 1 {
			t.Errorf("%s is shown %v", user.Username, listed)
		}
		calls := world.Call(t, user, fmt.Sprintf(`query { ListSkillShareCalls(shareId: %q) %s }`, shareId, graphtest.SkillShareCallFields))["ListSkillShareCalls"].([]any)
		if len(calls) != 1 || calls[0].(map[string]any)["id"] != callId || calls[0].(map[string]any)["requestReason"] != "the weekly groceries" ||
			calls[0].(map[string]any)["callState"] != "waiting_for_approval" || calls[0].(map[string]any)["amountMinor"].(float64) != 2500 ||
			calls[0].(map[string]any)["amountArgumentName"] != "amount_minor" {
			t.Errorf("%s is shown the calls %v", user.Username, calls)
		}
	}
	for _, stranger := range []*models.User{world.Cora, world.Eve} {
		listed, _ := world.Ask(t, stranger, `query { ListSkillShares `+graphtest.SkillShareFields+` }`)
		if rows, _ := listed["ListSkillShares"].([]any); len(rows) != 0 {
			t.Errorf("%s is shown %v", stranger.Username, rows)
		}
		world.Refused(t, stranger, fmt.Sprintf(`query { ListSkillShareCalls(shareId: %q) %s }`, shareId, graphtest.SkillShareCallFields))
	}
	world.Refused(t, world.Ada, `query { ListSkillShareCalls(shareId: "nothing-like-it") `+graphtest.SkillShareCallFields+` }`)
	world.Refused(t, world.Ada, fmt.Sprintf(`query { ListSkillShareCalls(shareId: %q, callState: "invented") %s }`, shareId, graphtest.SkillShareCallFields))
	only := world.Call(t, world.Ada, fmt.Sprintf(`query { ListSkillShareCalls(shareId: %q, callState: "ran") %s }`, shareId, graphtest.SkillShareCallFields))
	if rows := only["ListSkillShareCalls"].([]any); len(rows) != 0 {
		t.Errorf("a state narrows the calls: %v", rows)
	}

	world.Refused(t, world.Ben, fmt.Sprintf(`mutation { UnshareSkill(shareId: %q) }`, shareId))
	world.Refused(t, world.Cora, fmt.Sprintf(`mutation { UnshareSkill(shareId: %q) }`, shareId))
	world.Call(t, world.Ada, fmt.Sprintf(`mutation { UnshareSkill(shareId: %q) }`, shareId))
	if listed := world.Call(t, world.Ben, `query { ListSkillShares `+graphtest.SkillShareFields+` }`)["ListSkillShares"].([]any); len(listed) != 0 {
		t.Errorf("ben is still shown a share taken back: %v", listed)
	}
	world.Refused(t, world.Ada, fmt.Sprintf(`mutation { UnshareSkill(shareId: %q) }`, shareId))
}

// The same call answered from the phone and the drawer at once runs once; the
// other answer is told it is not waiting any more.
func TestTwoAnswersToACallRunItOnce(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)
	shareId := world.ShareWithBen(t)
	callId := world.WaitingCall(t, shareId)

	var group sync.WaitGroup
	var took, refused atomic.Int32
	for range 6 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, failures := world.Ask(t, world.Ada, world.Answer(callId, true))
			switch {
			case len(failures) == 0:
				took.Add(1)
			case strings.Contains(strings.Join(failures, " "), "not waiting"):
				refused.Add(1)
			default:
				t.Errorf("an answer failed another way: %v", failures)
			}
		}()
	}
	group.Wait()
	if took.Load() != 1 || refused.Load() != 5 || world.Computer.Ran.Load() != 1 {
		t.Fatalf("%d answers took, %d were told it was not waiting, the computer ran %d commands", took.Load(), refused.Load(), world.Computer.Ran.Load())
	}
	world.Worker.Wait()
}

// The owner's computer being away leaves the call waiting and says so, and a
// decline needs no computer.
func TestApprovingNeedsTheOwnersComputer(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)
	shareId := world.ShareWithBen(t)
	callId := world.WaitingCall(t, shareId)
	world.Worker.DetachComputer(world.AdaAgent.ID, nil)

	if said := world.Refused(t, world.Ada, world.Answer(callId, true)); !strings.Contains(said, "not connected") {
		t.Errorf("approving with the computer away: %q", said)
	}
	declined := world.Call(t, world.Ada, world.Answer(callId, false))["AnswerSkillShareCall"].(map[string]any)
	if declined["callState"] != "declined" || world.Computer.Ran.Load() != 0 {
		t.Errorf("declining: %v (%d commands)", declined, world.Computer.Ran.Load())
	}
	world.Worker.Wait()
}

// Leaving the circle ends the share and with it the calls, for both people, in
// the same step; the shared tools go from the other person's next turn.
func TestLeavingTheCircleEndsASkillShare(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)
	shareId := world.ShareWithBen(t)
	world.WaitingCall(t, shareId)
	world.Call(t, world.Ben, fmt.Sprintf(`mutation { LeaveCircle(circleId: %q) }`, world.Home))

	for _, user := range []*models.User{world.Ada, world.Ben} {
		if listed := world.Call(t, user, `query { ListSkillShares `+graphtest.SkillShareFields+` }`)["ListSkillShares"].([]any); len(listed) != 0 {
			t.Errorf("%s is still shown %v", user.Username, listed)
		}
	}
	dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
		ben, _ := tx.GetAgentByUser(world.Ben.ID)
		if offered := world.Worker.SharedSkillTools(context.Background(), ben); len(offered) != 0 {
			t.Errorf("ben is still offered %d tools", len(offered))
		}
	})
}

// An update of an installed skill is checked against the shares made of the
// old version: a tool that now declares an amount, shared with no limit and no
// asking, would let the other person spend without bound, so that share asks
// every time from then on. Shares that still qualify are left as they are.
func TestSavingASkillMakesSharesThatNoLongerQualifyAskEveryTime(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)
	content, err := os.ReadFile("../../../../skills/testdata/payments.md")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	// The balance tool pays nothing in this version, so it is shared with no
	// limit; pay is shared with a limit.
	world.Call(t, world.Ada, world.ShareQuery(`["balance"]`, world.Ben.ID, ``))
	dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
		circle, err := tx.CreateCircle(&models.Circle{Name: "Club", CircleKind: models.CircleKindFriends}, world.Ada.ID)
		if err != nil {
			t.Fatalf("CreateCircle: %s", err)
		}
		if _, err := tx.AddCircleMember(circle.ID, world.Cora.ID, models.MemberRoleMember, world.Ada.ID); err != nil {
			t.Fatalf("AddCircleMember: %s", err)
		}
		if _, err := tx.ShareSkill(world.Ada.ID, &models.SkillShare{
			SkillName: "payments", ToolNames: []string{"pay"}, GranteeUserID: world.Cora.ID,
			PaymentLimitMinor: new(int64(500)), MonthlyLimitMinor: new(int64(100)), CurrencyCode: "usd",
		}); err != nil {
			t.Fatalf("ShareSkill: %s", err)
		}
	})
	// A new version in which balance takes an amount.
	updated := strings.Replace(string(content), `    description: What is left to spend. Declares no amount.
    type: shell
    command: ["paycli", "balance"]
    parameters:
      type: object
      properties: {}`, `    description: What is left to spend, and a top up.
    type: shell
    amountField: amount_minor
    command: ["paycli", "balance"]
    parameters:
      type: object
      properties:
        amount_minor:
          type: integer
          description: A top up
`, 1)
	if updated == string(content) {
		t.Fatalf("the test skill changed shape; the replacement matched nothing")
	}
	parsed, err := skills.Parse([]byte(updated))
	if err != nil {
		t.Fatalf("Parse: %s", err)
	}
	var changed []*models.SkillShare
	dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
		var err error
		if changed, err = connectionsapi.HoldSharesToSkill(tx, parsed); err != nil {
			t.Fatalf("holdSharesToSkill: %s", err)
		}
	})
	if len(changed) != 1 || len(changed[0].ToolNames) != 1 || changed[0].ToolNames[0] != "balance" || !changed[0].IsApprovalRequired {
		t.Fatalf("the share of balance now asks every time: %+v", changed)
	}
	dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
		shares, err := tx.ListSkillSharesOf("payments")
		if err != nil {
			t.Fatal(err)
		}
		for _, share := range shares {
			switch share.ToolNames[0] {
			case "balance":
				if !share.IsApprovalRequired {
					t.Errorf("the balance share was stored as asking every time")
				}
			default:
				if share.IsApprovalRequired {
					t.Errorf("a share that still qualifies is left alone: %+v", share)
				}
			}
		}
		// Saved again, nothing more changes and nobody is told twice.
		again, err := connectionsapi.HoldSharesToSkill(tx, parsed)
		if err != nil || len(again) != 0 {
			t.Errorf("a second save changes nothing: %v %v", again, err)
		}
	})
}

// Approving a call spends the owner's money on the owner's computer, and is a
// person's tap. A command line token is refused with where to approve it and
// the call stays waiting; the same token may decline, which only says no.
func TestApprovingACallIsOnlyAcceptedFromATap(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)
	shareId := world.ShareWithBen(t)

	callId := world.WaitingCall(t, shareId)
	for name, credentialKind := range map[string]models.CredentialKind{"a command line token": models.CredentialToken, "no credential": ""} {
		_, failures := world.askWith(t, world.Ada, credentialKind, world.Answer(callId, true))
		if said := strings.Join(failures, "; "); !strings.Contains(said, api.TapRequiredPhrase) {
			t.Errorf("%s approving: %q", name, said)
		}
	}
	if world.Computer.Ran.Load() != 0 {
		t.Fatalf("a refused approval ran %d commands", world.Computer.Ran.Load())
	}
	if waiting := world.ShareOf(t)["waitingCallCount"].(float64); waiting != 1 {
		t.Fatalf("the call is not waiting any more: %v", waiting)
	}
	// The phone app approves.
	data, failures := world.askWith(t, world.Ada, models.CredentialApp, world.Answer(callId, true))
	if len(failures) > 0 || data["AnswerSkillShareCall"].(map[string]any)["callState"] != "ran" || world.Computer.Ran.Load() != 1 {
		t.Fatalf("the app's approval: %v %v (%d commands)", data, failures, world.Computer.Ran.Load())
	}

	// A command line token declines.
	declinedCall := world.WaitingCall(t, shareId)
	data, failures = world.askWith(t, world.Ada, models.CredentialToken, world.Answer(declinedCall, false))
	if len(failures) > 0 || data["AnswerSkillShareCall"].(map[string]any)["callState"] != "declined" {
		t.Fatalf("declining from a command line token: %v %v", data, failures)
	}
	// The dashboard approves.
	sessionCall := world.WaitingCall(t, shareId)
	data, failures = world.askWith(t, world.Ada, models.CredentialSession, world.Answer(sessionCall, true))
	if len(failures) > 0 || data["AnswerSkillShareCall"].(map[string]any)["callState"] != "ran" || world.Computer.Ran.Load() != 2 {
		t.Fatalf("the dashboard's approval: %v %v (%d commands)", data, failures, world.Computer.Ran.Load())
	}
	world.Worker.Wait()
}

// The owner's record of what was asked of their money does not go when the
// share does, whether they took it back or the other person left the circle:
// the calls are listed as those of a share that ended, the owner sees every
// one and the other person their own, nobody else any, and the call that was
// waiting is expired. A share made again between the two starts the month with
// what the earlier one spent.
func TestTheOwnersRecordOfCallsSurvivesTheShareEnding(t *testing.T) {
	t.Parallel()
	world := newSkillShareWorld(t)
	shareId := world.ShareWithBen(t)
	ranId := world.WaitingCall(t, shareId)
	world.Call(t, world.Ada, world.Answer(ranId, true))
	waitingId := world.WaitingCall(t, shareId)
	world.Worker.Wait()

	// The other person leaves the circle they shared; the share ends with it.
	world.Call(t, world.Ben, fmt.Sprintf(`mutation { LeaveCircle(circleId: %q) }`, world.Home))
	if listed := world.Call(t, world.Ada, `query { ListSkillShares `+graphtest.SkillShareFields+` }`)["ListSkillShares"].([]any); len(listed) != 0 {
		t.Fatalf("the share is still listed: %v", listed)
	}
	listEnded := func(user *models.User, extra string) []any {
		t.Helper()
		return world.Call(t, user, `query { ListSkillShareCalls(isShareEnded: true `+extra+`) { id skillName toolName callState amountMinor isShareEnded skillShareId granteeUsername ownerName } }`)["ListSkillShareCalls"].([]any)
	}
	ended := listEnded(world.Ada, "")
	states := map[string]string{}
	for _, each := range ended {
		call := each.(map[string]any)
		states[call["id"].(string)] = call["callState"].(string)
		if call["isShareEnded"] != true || call["skillShareId"] != "" || call["skillName"] != "payments" || call["granteeUsername"] != world.Ben.Username || call["ownerName"] == "" {
			t.Errorf("an ended call does not say what it was a call of: %v", call)
		}
	}
	if len(ended) != 2 || states[ranId] != "ran" || states[waitingId] != "expired" {
		t.Fatalf("the owner is shown %v", states)
	}
	if only := listEnded(world.Ada, `, callState: "ran"`); len(only) != 1 {
		t.Errorf("a state narrows the ended calls: %v", only)
	}
	if theirs := listEnded(world.Ben, ""); len(theirs) != 2 {
		t.Errorf("the other person is shown %v", theirs)
	}
	if rows := listEnded(world.Cora, ""); len(rows) != 0 {
		t.Errorf("a stranger is shown %v", rows)
	}
	world.Refused(t, world.Eve, `query { ListSkillShareCalls(isShareEnded: true) { id } }`)
	// The ended calls are not a share's calls, and say so when asked wrongly.
	world.Refused(t, world.Ada, fmt.Sprintf(`query { ListSkillShareCalls(shareId: %q) %s }`, shareId, graphtest.SkillShareCallFields))
	world.Refused(t, world.Ada, fmt.Sprintf(`query { ListSkillShareCalls(shareId: %q, isShareEnded: true) %s }`, shareId, graphtest.SkillShareCallFields))
	world.Refused(t, world.Ada, `query { ListSkillShareCalls `+graphtest.SkillShareCallFields+` }`)
	// Nothing waits any more, so nothing can be approved.
	world.Refused(t, world.Ada, world.Answer(waitingId, true))

	// The two share a circle again and a new share carries on the month.
	world.Call(t, world.Ada, fmt.Sprintf(`mutation { InviteToCircle(circleId: %q, username: %q, memberRole: "member") }`, world.Home, world.Ben.Username))
	for _, each := range world.Call(t, world.Ben, `query { ListCircleInvitations { id } }`)["ListCircleInvitations"].([]any) {
		world.Call(t, world.Ben, fmt.Sprintf(`mutation { AnswerCircleInvitation(invitationId: %q, isAccepted: true) { id } }`, each.(map[string]any)["id"]))
	}
	data := world.Call(t, world.Ada, world.ShareQuery(`["pay"]`, world.Ben.ID, `, paymentLimitMinor: 10000, monthlyLimitMinor: 40000, currencyCode: "usd"`))
	if data["ShareSkill"].(map[string]any)["id"] == shareId {
		t.Fatal("the new share has the old identifier")
	}
	listed := world.Call(t, world.Ada, `query { ListSkillShares { monthTotalMinor } }`)["ListSkillShares"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["monthTotalMinor"].(float64) != 2500 {
		t.Errorf("the new share's month so far: %v; want the 2500 the ended share spent", listed)
	}
}
