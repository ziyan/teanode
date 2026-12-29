// Package agentprofile is the agent's own profile, as the person tells it
// in conversation: what it is called, which language it talks in, and the
// lines the person wants added to its standing instructions. It is also
// where the person's word about the agent starting conversations on its
// own is kept: its introduction done, not now, no more suggestions, no
// alerts, and "don't tell me about these". It is also where
// the person asks to see, add or stop what the agent follows: a bill, a
// parcel, a deadline, a coming event.
package agentprofile

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/agent/tools/operator"
	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// NotNowLasts is how long "not now" keeps the agent from starting a
// conversation on its own, for any reason.
const NotNowLasts = 24 * time.Hour

func init() {
	tools.Register(func() []*tools.Tool {
		return []*tools.Tool{
			{
				Name: "agent_profile", Family: tools.FamilyGeneral, Core: true, Risk: tools.RiskWrite,
				Description: "Your own profile, as the person tells it to you. `set` changes your name, the language you talk to them in, the voice your answers are read aloud in on a voice call (speech_voice; warm and calm: marin, cedar; bright: coral, nova, shimmer; deeper: ash, onyx, echo; empty for the server's), or adds a line to your standing instructions (never replaces them). `onboarding_done` ends your introduction. `not_now` keeps you from starting a conversation on your own for a day. `no_more_suggestions` switches off what you suggest on your own (ideas to try, checks of what you remember), only when they say they never want them; stopping one check or dismissing one idea is not that. `suggestions_on` switches them back on. `no_alerts` stops you telling them unasked what their mail says they should know, only when they want none at all; `alerts_on` starts it again. When they say not to be told about something like an alert again, `mute_alert`: by default what the alert was about (the burst, or the sender of a single message), or by mute_scope its subject, its sender, the sender's domain or its kind; the alert whose id they answered (each alert's line names it), else the latest; or give mute_target to name the address, domain, subject or kind (burst, budget, or a category such as notification) yourself, whose scope is read from it when left out. A budget alert mutes by default its spending category (mute_scope spendingCategory, mute_target the spending category's id); kind budget mutes every budget and savings target alert. `unmute_alert` takes one back, by mute_scope and mute_target. `unattended` says what you may do without their word when they are not there (outward: speak for them, such as sending mail; money: spend or move their money; destructive: what cannot be undone; granting: giving somebody access; listed: tools on their ask-me-first list); `set_unattended` replaces that list with unattended_allowed_risks, only when they ask, and they confirm it. `list_follow_ups` shows what you are following for them (bills, parcels, deadlines and coming events you read out of their mail; is_open_only false adds what is over); use it when they ask what is due, on its way or coming up, and to find an id. `add_follow_up` when they ask you to keep track of something (\"track this parcel\", \"remind me when the water bill is due\"): follow_up_kind bill, parcel, deadline or event, follow_up_title, and due_on as YYYY-MM-DD (a parcel may leave it out; a bill also needs amount, with payee and currency_code if known; a parcel its tracking_number and carrier; an event its place); work out the day from what they said, ask if you cannot. `stop_follow_up` when they say to stop following something (\"stop following that bill\", \"I already dealt with it\"): by follow_up_id from list_follow_ups, or by words of its follow_up_title. Stopping keeps it on record and nothing more is said about it; to stop being told about a whole kind (\"no more parcel alerts\"), mute_alert with mute_scope kind and mute_target bill, parcel, deadline or event, or follow_up for all of them. For the person's own name use account_update.",
				Parameters: tools.Object(map[string]any{
					"action":          tools.EnumProperty("what to do", "set", "onboarding_done", "not_now", "no_more_suggestions", "suggestions_on", "no_alerts", "alerts_on", "mute_alert", "unmute_alert", "list_follow_ups", "add_follow_up", "stop_follow_up", "unattended", "set_unattended"),
					"agent_name":      tools.StringProperty("for set: what they want to call you"),
					"language":        tools.StringProperty("for set: the language to talk to them in, as a tag: en, ja, zh"),
					"speech_voice":    tools.StringProperty("for set: the voice to read your answers aloud in on a voice call, one of " + strings.Join(config.VoiceSpeechVoices, ", ") + "; \"default\" for the server's"),
					"add_instruction": tools.StringProperty("for set: one line to add to your standing instructions, in their words: what they want help with, how they like to be written to"),
					"alert_id":        tools.StringProperty("for mute_alert: the alert to mute from; the latest when left out"),
					"mute_scope":      tools.EnumProperty("for mute_alert and unmute_alert: what to match; for mute_alert, left out, what the alert was about, or what mute_target reads as", string(models.AlertMuteSubjectKey), string(models.AlertMuteSender), string(models.AlertMuteDomain), string(models.AlertMuteKind), string(models.AlertMuteSpendingCategory)),
					"mute_target":     tools.StringProperty("for mute_alert: the address, domain, subject key or kind (burst, budget, follow_up, bill, parcel, deadline, event, or a category such as notification), when not taken from the alert; for unmute_alert: the one to take back"),
					"follow_up_id":    tools.StringProperty("for stop_follow_up: the id list_follow_ups gave"),
					"follow_up_kind":  tools.EnumProperty("for add_follow_up: what sort of thing it is", string(models.AgentFollowUpBill), string(models.AgentFollowUpParcel), string(models.AgentFollowUpDeadline), string(models.AgentFollowUpEvent)),
					"follow_up_title": tools.StringProperty("for add_follow_up: one line saying what it is, in the person's language; for stop_follow_up, instead of follow_up_id: words of the title"),
					"due_on":          tools.StringProperty("for add_follow_up: the day it is due, arrives or happens, YYYY-MM-DD"),
					"payee":           tools.StringProperty("for add_follow_up of a bill: who is to be paid"),
					"amount":          tools.StringProperty("for add_follow_up of a bill: how much, such as 84.20"),
					"currency_code":   tools.StringProperty("for add_follow_up of a bill: the currency code, such as USD"),
					"carrier":         tools.StringProperty("for add_follow_up of a parcel: who carries it"),
					"tracking_number": tools.StringProperty("for add_follow_up of a parcel: its tracking number"),
					"place":           tools.StringProperty("for add_follow_up of an event: where"),
					"is_open_only":    tools.BooleanProperty("for list_follow_ups: true (the default) leaves out what is over; false adds the closed, expired and stopped"),
					"unattended_allowed_risks": map[string]any{
						"type":        "array",
						"description": "for set_unattended: every kind of action you may take without their word when they are not there; an empty list allows none",
						"items":       map[string]any{"type": "string", "enum": []string{string(models.UnattendedRiskOutward), string(models.UnattendedRiskMoney), string(models.UnattendedRiskDestructive), string(models.UnattendedRiskGranting), string(models.UnattendedRiskListed)}},
					},
				}, "action"),
				// Reading what is allowed is a read; changing it gives the
				// agent more or less room to act alone, which the person
				// confirms.
				RiskOf: func(raw json.RawMessage) tools.Risk {
					var asked arguments
					if json.Unmarshal(raw, &asked) != nil {
						return ""
					}
					switch strings.ToLower(strings.TrimSpace(asked.Action)) {
					case "unattended", "list_follow_ups":
						return tools.RiskRead
					case "set_unattended":
						return tools.RiskGranting
					}
					return ""
				},
				Preview: tools.PreviewOf(func(call arguments) string {
					switch strings.TrimSpace(call.Action) {
					case "set":
						changing := []string{}
						if strings.TrimSpace(call.AgentName) != "" {
							changing = append(changing, fmt.Sprintf("call the agent %q", strings.TrimSpace(call.AgentName)))
						}
						if strings.TrimSpace(call.Language) != "" {
							changing = append(changing, "talk in "+strings.TrimSpace(call.Language))
						}
						if strings.TrimSpace(call.SpeechVoice) != "" {
							changing = append(changing, "speak in the voice "+strings.TrimSpace(call.SpeechVoice))
						}
						if strings.TrimSpace(call.AddInstruction) != "" {
							changing = append(changing, "remember an instruction")
						}
						if len(changing) == 0 {
							return "Change the agent's profile"
						}
						return "Agent profile: " + strings.Join(changing, ", ")
					case "onboarding_done":
						return "End the agent's introduction"
					case "not_now":
						return "Keep the agent from starting conversations for a day"
					case "no_more_suggestions":
						return "Switch the agent's suggestions off"
					case "suggestions_on":
						return "Switch the agent's suggestions on"
					case "no_alerts":
						return "Switch the agent's alerts off"
					case "alerts_on":
						return "Switch the agent's alerts on"
					case "mute_alert":
						return "Stop the agent telling you about these"
					case "unmute_alert":
						return "Let the agent tell you about these again"
					case "list_follow_ups":
						return "Show what the agent is following"
					case "add_follow_up":
						if title := strings.TrimSpace(call.FollowUpTitle); title != "" {
							return "Follow " + title
						}
						return "Follow something for you"
					case "stop_follow_up":
						return "Stop following something"
					case "unattended":
						return "Say what the agent may do when you are not there"
					case "set_unattended":
						if len(call.UnattendedAllowedRisks) == 0 {
							return "When you are not there, the agent does nothing that needs your word"
						}
						return "When you are not there, the agent may do without your word: " + strings.Join(call.UnattendedAllowedRisks, ", ")
					}
					return "Change the agent's profile"
				}),
				Run:     run,
				Overlay: overlay,
			},
		}
	})
}

type arguments struct {
	Action         string `json:"action"`
	AgentName      string `json:"agent_name"`
	Language       string `json:"language"`
	SpeechVoice    string `json:"speech_voice"`
	AddInstruction string `json:"add_instruction"`
	AlertID        string `json:"alert_id"`
	MuteScope      string `json:"mute_scope"`
	MuteTarget     string `json:"mute_target"`

	FollowUpID     string `json:"follow_up_id"`
	FollowUpKind   string `json:"follow_up_kind"`
	FollowUpTitle  string `json:"follow_up_title"`
	DueOn          string `json:"due_on"`
	Payee          string `json:"payee"`
	Amount         string `json:"amount"`
	CurrencyCode   string `json:"currency_code"`
	Carrier        string `json:"carrier"`
	TrackingNumber string `json:"tracking_number"`
	Place          string `json:"place"`
	IsOpenOnly     *bool  `json:"is_open_only"`

	// UnattendedAllowedRisks is the new list for set_unattended.
	UnattendedAllowedRisks []string `json:"unattended_allowed_risks"`
}

func run(ctx context.Context, call *tools.Call) (*tools.Result, error) {
	asked, err := tools.DecodeArguments[arguments](call)
	if err != nil {
		return nil, err
	}
	current, err := tools.RunFrom(ctx)
	if err != nil {
		return nil, err
	}
	agent := current.Agent()
	if agent == nil {
		return nil, fmt.Errorf("agentprofile: there is no agent")
	}
	now := time.Now()
	switch action := strings.ToLower(strings.TrimSpace(asked.Action)); action {
	case "set":
		return set(ctx, current, agent, asked)
	case "onboarding_done":
		if err := mark(ctx, current, agent.ID, nil, &now, nil); err != nil {
			return nil, err
		}
		return noted("your introduction is over"), nil
	case "not_now":
		until := now.Add(NotNowLasts)
		if err := mark(ctx, current, agent.ID, nil, nil, &until); err != nil {
			return nil, err
		}
		return noted("you will not start a conversation on your own until " + until.In(tools.Location(current.Owner())).Format("Monday 15:04")), nil
	case "unattended":
		allowed := []string{}
		for _, unattendedRisk := range agent.UnattendedAllowedRisks {
			allowed = append(allowed, string(unattendedRisk))
		}
		if len(allowed) == 0 {
			return noted("when the person is not there you do nothing that needs their word; such a call is refused and you say what you would have done"), nil
		}
		return noted("when the person is not there you may do without their word what is " + strings.Join(allowed, ", ") + "; anything else that needs it is refused"), nil
	case "set_unattended":
		// Only the person, on a card they answered: never a run nobody is
		// watching, a subagent of one, or a call let through by what they
		// allow the agent alone -- one kind allowed must not become the
		// means to allow the rest.
		if !current.CanAsk() || call.IsConfirmedUnattended {
			return nil, fmt.Errorf("agentprofile: only the person changes what you may do when they are not there; ask them, or they set it under When you are not there on their agent's settings")
		}
		variables := map[string]any{"unattendedAllowedRisks": asked.UnattendedAllowedRisks}
		if asked.UnattendedAllowedRisks == nil {
			variables["unattendedAllowedRisks"] = []string{}
		}
		if _, err := operator.Execute(ctx, `mutation ($unattendedAllowedRisks: [String!]) { UpdateAgent(unattendedAllowedRisks: $unattendedAllowedRisks) { agent { id } } }`, variables); err != nil {
			return nil, err
		}
		return noted("saved: what you may do when they are not there is now " + strings.Join(asked.UnattendedAllowedRisks, ", ") + "; nothing else that needs their word"), nil
	case "no_more_suggestions":
		if _, err := operator.Execute(ctx, `mutation { UpdateAgent(isSuggestionsEnabled: false) { agent { id } } }`, nil); err != nil {
			return nil, err
		}
		return noted("suggestions are off: you will not offer an idea or check what you remember on your own; the person can switch them on again in the agent's settings"), nil
	case "suggestions_on":
		if _, err := operator.Execute(ctx, `mutation { UpdateAgent(isSuggestionsEnabled: true) { agent { id } } }`, nil); err != nil {
			return nil, err
		}
		return noted("suggestions are on"), nil
	case "no_alerts":
		if _, err := operator.Execute(ctx, `mutation { UpdateAgent(isAlertsEnabled: false) { agent { id } } }`, nil); err != nil {
			return nil, err
		}
		return noted("alerts are off: you will not tell them about their mail unasked; the person can switch them on again in the agent's settings"), nil
	case "alerts_on":
		if _, err := operator.Execute(ctx, `mutation { UpdateAgent(isAlertsEnabled: true) { agent { id } } }`, nil); err != nil {
			return nil, err
		}
		return noted("alerts are on"), nil
	case "mute_alert":
		return muteAlert(ctx, asked)
	case "unmute_alert":
		return unmuteAlert(ctx, asked)
	case "list_follow_ups":
		return listFollowUps(ctx, asked)
	case "add_follow_up":
		return addFollowUp(ctx, asked)
	case "stop_follow_up":
		return stopFollowUp(ctx, asked)
	default:
		return nil, fmt.Errorf("agentprofile: %q is not set, onboarding_done, not_now, no_more_suggestions, suggestions_on, no_alerts, alerts_on, mute_alert, unmute_alert, list_follow_ups, add_follow_up or stop_follow_up", action)
	}
}

// muteAlert is "don't tell me about these", through the same operation as
// the Mute button on the agent page. Said after an alert, "these" is the
// latest one.
func muteAlert(ctx context.Context, asked arguments) (*tools.Result, error) {
	// A scope left out is the server's to choose: what the alert was
	// about, or what the target reads as.
	variables := map[string]any{}
	if muteScope := strings.TrimSpace(asked.MuteScope); muteScope != "" {
		variables["muteScope"] = muteScope
	}
	if target := strings.TrimSpace(asked.MuteTarget); target != "" {
		variables["muteTarget"] = target
	} else {
		alertId := strings.TrimSpace(asked.AlertID)
		if alertId == "" {
			var listed struct {
				ListAgentAlerts []struct {
					ID string `json:"id"`
				} `json:"ListAgentAlerts"`
			}
			if err := tools.MustRun(ctx).Operations().Execute(ctx, client.DocumentListAgentAlerts, map[string]any{"first": 1}, &listed); err != nil {
				return nil, err
			}
			if len(listed.ListAgentAlerts) == 0 {
				return nil, fmt.Errorf("agentprofile: you have told them nothing unasked yet; give mute_scope and mute_target to name what to mute")
			}
			alertId = listed.ListAgentAlerts[0].ID
		}
		variables["alertId"] = alertId
	}
	var muted struct {
		MuteAgentAlert struct {
			MuteScope  string `json:"muteScope"`
			MuteTarget string `json:"muteTarget"`
		} `json:"MuteAgentAlert"`
	}
	if err := tools.MustRun(ctx).Operations().Execute(ctx, client.DocumentMuteAgentAlert, variables, &muted); err != nil {
		return nil, err
	}
	tools.RecordGoalArtifact(ctx, models.GoalArtifactAlertMute, muted.MuteAgentAlert.MuteTarget,
		fmt.Sprintf("alerts muted for %s %s", muted.MuteAgentAlert.MuteScope, muted.MuteAgentAlert.MuteTarget))
	return noted(fmt.Sprintf("muted %s %q: you will not tell them about it unasked; the person can unmute it on the agent page", muted.MuteAgentAlert.MuteScope, muted.MuteAgentAlert.MuteTarget)), nil
}

// unmuteAlert takes a mute back, found by what it matches.
func unmuteAlert(ctx context.Context, asked arguments) (*tools.Result, error) {
	muteScope, muteTarget := strings.TrimSpace(asked.MuteScope), strings.ToLower(strings.TrimSpace(asked.MuteTarget))
	var listed struct {
		ListAgentAlertMutes []struct {
			ID         string `json:"id"`
			MuteScope  string `json:"muteScope"`
			MuteTarget string `json:"muteTarget"`
		} `json:"ListAgentAlertMutes"`
	}
	if err := tools.MustRun(ctx).Operations().Execute(ctx, client.DocumentListAgentAlertMutes, nil, &listed); err != nil {
		return nil, err
	}
	names := []string{}
	for _, mute := range listed.ListAgentAlertMutes {
		if strings.ToLower(mute.MuteTarget) == muteTarget && (muteScope == "" || mute.MuteScope == muteScope) {
			if _, err := operator.Execute(ctx, client.DocumentUnmuteAgentAlert, map[string]any{"muteId": mute.ID}); err != nil {
				return nil, err
			}
			return noted(fmt.Sprintf("unmuted %s %q", mute.MuteScope, mute.MuteTarget)), nil
		}
		names = append(names, fmt.Sprintf("%s %q", mute.MuteScope, mute.MuteTarget))
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("agentprofile: nothing is muted")
	}
	return nil, fmt.Errorf("agentprofile: no mute matches %q; muted are: %s", muteTarget, strings.Join(names, ", "))
}

// followUp is a follow-up as the operations return it.
type followUp struct {
	ID             string `json:"id"`
	FollowUpKind   string `json:"followUpKind"`
	FollowUpTitle  string `json:"followUpTitle"`
	Payee          string `json:"payee"`
	Carrier        string `json:"carrier"`
	Amount         string `json:"amount"`
	CurrencyCode   string `json:"currencyCode"`
	TrackingNumber string `json:"trackingNumber"`
	DueOn          string `json:"dueOn"`
	Place          string `json:"place"`
	SourceURL      string `json:"sourceUrl"`
	FollowUpState  string `json:"followUpState"`
	ClosedReason   string `json:"closedReason"`
}

// line is a follow-up in a line the model can read and quote: the day, the
// kind and the title, then what the kind has, and the id to stop it by.
func (self followUp) line() string {
	parts := []string{}
	for _, part := range []string{self.Payee, strings.TrimSpace(self.Amount + " " + self.CurrencyCode), self.Carrier, self.TrackingNumber, self.Place, self.SourceURL} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	line := self.DueOn
	if line == "" {
		line = "no day"
	}
	line += " " + self.FollowUpKind + ": " + self.FollowUpTitle
	if len(parts) > 0 {
		line += " (" + strings.Join(parts, ", ") + ")"
	}
	if self.FollowUpState != "open" {
		line += " [" + self.FollowUpState
		if self.ClosedReason != "" {
			line += ": " + self.ClosedReason
		}
		line += "]"
	}
	return line + " id " + self.ID
}

// listedFollowUps is what the agent follows, as the same operation the
// Following list and the command line read gives it.
func listedFollowUps(ctx context.Context, isOpenOnly bool) ([]followUp, error) {
	var listed struct {
		ListAgentFollowUps []followUp `json:"ListAgentFollowUps"`
	}
	if err := tools.MustRun(ctx).Operations().Execute(ctx, client.DocumentListAgentFollowUps, map[string]any{"isOpenOnly": isOpenOnly}, &listed); err != nil {
		return nil, err
	}
	return listed.ListAgentFollowUps, nil
}

// listFollowUps says what the agent is following, one line each.
func listFollowUps(ctx context.Context, asked arguments) (*tools.Result, error) {
	isOpenOnly := asked.IsOpenOnly == nil || *asked.IsOpenOnly
	listed, err := listedFollowUps(ctx, isOpenOnly)
	if err != nil {
		return nil, err
	}
	if len(listed) == 0 {
		if isOpenOnly {
			return noted("you are not following anything for them: no bill, parcel, deadline or event is open"), nil
		}
		return noted("you have never followed anything for them"), nil
	}
	lines := make([]string, 0, len(listed))
	for _, each := range listed {
		lines = append(lines, each.line())
	}
	return &tools.Result{Content: strings.Join(lines, "\n")}, nil
}

// addFollowUp follows what the person named, through the same operation as
// the dashboard's and the command line's.
func addFollowUp(ctx context.Context, asked arguments) (*tools.Result, error) {
	variables := map[string]any{"followUpKind": strings.TrimSpace(asked.FollowUpKind), "followUpTitle": strings.TrimSpace(asked.FollowUpTitle)}
	for name, given := range map[string]string{
		"dueOn": asked.DueOn, "payee": asked.Payee, "amount": asked.Amount, "currencyCode": asked.CurrencyCode,
		"carrier": asked.Carrier, "trackingNumber": asked.TrackingNumber, "place": asked.Place,
	} {
		if given = strings.TrimSpace(given); given != "" {
			variables[name] = given
		}
	}
	var added struct {
		AddAgentFollowUp followUp `json:"AddAgentFollowUp"`
	}
	if err := tools.MustRun(ctx).Operations().Execute(ctx, client.DocumentAddAgentFollowUp, variables, &added); err != nil {
		return nil, err
	}
	return noted("following " + added.AddAgentFollowUp.line() + ": you will remind them as its day comes, and the person can stop it on the agent page"), nil
}

// stopFollowUp stops following one, by its id or by words of its title.
// Asked "stop following that bill", the model has no id in front of it, so
// the title is matched against what is open; more than one match is
// listed and none is stopped.
func stopFollowUp(ctx context.Context, asked arguments) (*tools.Result, error) {
	followUpId := strings.TrimSpace(asked.FollowUpID)
	if followUpId == "" {
		words := strings.ToLower(strings.TrimSpace(asked.FollowUpTitle))
		if words == "" {
			return nil, fmt.Errorf("agentprofile: say which: give follow_up_id from list_follow_ups, or words of its follow_up_title")
		}
		listed, err := listedFollowUps(ctx, true)
		if err != nil {
			return nil, err
		}
		matches := []followUp{}
		for _, each := range listed {
			if strings.Contains(strings.ToLower(each.FollowUpTitle), words) {
				matches = append(matches, each)
			}
		}
		switch len(matches) {
		case 0:
			return nil, fmt.Errorf("agentprofile: nothing you are following has %q in its title; list_follow_ups shows what is open", words)
		case 1:
			followUpId = matches[0].ID
		default:
			lines := make([]string, 0, len(matches))
			for _, each := range matches {
				lines = append(lines, each.line())
			}
			return nil, fmt.Errorf("agentprofile: more than one matches %q; ask which, or give follow_up_id: %s", words, strings.Join(lines, "; "))
		}
	}
	// An id with words beside it is held to them: a model that carried an
	// id over from another follow-up stopped that one, whose title said
	// nothing like the bill it meant.
	if words := strings.TrimSpace(asked.FollowUpTitle); words != "" && strings.TrimSpace(asked.FollowUpID) != "" {
		listed, err := listedFollowUps(ctx, true)
		if err != nil {
			return nil, err
		}
		for _, each := range listed {
			if each.ID == followUpId && !isTitleNamed(each.FollowUpTitle, words) {
				return nil, fmt.Errorf("agentprofile: follow_up_id %s is %q, not %q; nothing was stopped. list_follow_ups shows each one's id", followUpId, each.FollowUpTitle, words)
			}
		}
	}
	var stopped struct {
		StopAgentFollowUp followUp `json:"StopAgentFollowUp"`
	}
	if err := tools.MustRun(ctx).Operations().Execute(ctx, client.DocumentStopAgentFollowUp, map[string]any{"followUpId": followUpId}, &stopped); err != nil {
		return nil, err
	}
	if stopped.StopAgentFollowUp.FollowUpState != "stopped" {
		return noted("it was already " + stopped.StopAgentFollowUp.FollowUpState + ", so there was nothing to stop: " + stopped.StopAgentFollowUp.line()), nil
	}
	return noted("stopped following " + stopped.StopAgentFollowUp.FollowUpTitle + ": you will say nothing more about it"), nil
}

// isTitleNamed says whether words given for a follow-up name its title: the
// one holds the other, or they share a word of four letters or more that is
// not one every follow-up could have.
func isTitleNamed(title, words string) bool {
	title, words = strings.ToLower(title), strings.ToLower(words)
	if strings.Contains(title, words) || strings.Contains(words, title) {
		return true
	}
	titleWords := map[string]bool{}
	for _, word := range strings.FieldsFunc(title, isNotWordRune) {
		titleWords[word] = true
	}
	for _, word := range strings.FieldsFunc(words, isNotWordRune) {
		if utf8.RuneCountInString(word) >= 4 && !genericFollowUpWords[word] && titleWords[word] {
			return true
		}
	}
	return false
}

// genericFollowUpWords are words of a title that do not tell one follow-up
// from another.
var genericFollowUpWords = map[string]bool{
	"bill": true, "bills": true, "payment": true, "deadline": true, "reminder": true, "account": true,
	"withdrawal": true, "order": true, "parcel": true, "follow": true, "due": true, "paid": true,
}

func isNotWordRune(character rune) bool {
	return !unicode.IsLetter(character) && !unicode.IsDigit(character)
}

// set changes the profile through the same mutation the settings page
// uses, so it is held to the same permission and written to the same
// audit log.
func set(ctx context.Context, current tools.Run, agent *models.Agent, asked arguments) (*tools.Result, error) {
	variables := map[string]any{}
	said := []string{}
	if name := strings.TrimSpace(asked.AgentName); name != "" {
		variables["name"] = name
		said = append(said, fmt.Sprintf("you are called %q", name))
	}
	if language := strings.TrimSpace(asked.Language); language != "" {
		variables["language"] = language
		said = append(said, "you talk in "+language)
	}
	if speechVoice := strings.ToLower(strings.TrimSpace(asked.SpeechVoice)); speechVoice != "" {
		if speechVoice == "default" {
			variables["speechVoice"] = ""
			said = append(said, "your answers are read aloud in the server's voice")
		} else {
			variables["speechVoice"] = speechVoice
			said = append(said, "your answers are read aloud in the voice "+speechVoice+", from the next sentence")
		}
	}
	if line := strings.TrimSpace(asked.AddInstruction); line != "" {
		// Every later turn reads the instructions as the person's own
		// words, so a run nobody is watching, which may have read a
		// stranger's mail or page, does not write them.
		if !current.CanAsk() {
			return nil, fmt.Errorf("agentprofile: only a conversation with the person adds to your standing instructions; say what you would have added, and they can add it when they are there")
		}
		// Added under what is there, never in its place: the instructions
		// are the person's own words, and a line from one conversation is
		// not a reason to lose the rest.
		instructions := strings.TrimSpace(agent.Instructions)
		if !strings.Contains(instructions, line) {
			if instructions != "" {
				instructions += "\n"
			}
			instructions += line
		}
		variables["instructions"] = instructions
		said = append(said, "the line is in your instructions")
	}
	if len(variables) == 0 {
		return nil, fmt.Errorf("agentprofile: nothing to set: give agent_name, language, speech_voice or add_instruction")
	}
	if _, err := operator.Execute(ctx, `mutation ($name: String, $language: String, $speechVoice: String, $instructions: String) { UpdateAgent(name: $name, language: $language, speechVoice: $speechVoice, instructions: $instructions) { agent { id } } }`, variables); err != nil {
		return nil, err
	}
	return noted(strings.Join(said, "; ")), nil
}

func mark(ctx context.Context, current tools.Run, agentId string, spokeFirstAt, onboardedAt, snoozedUntil *time.Time) error {
	return current.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		return tx.MarkAgentSpokeFirst(agentId, spokeFirstAt, onboardedAt, snoozedUntil)
	})
}

func noted(line string) *tools.Result {
	return &tools.Result{Content: line, Note: line}
}

// overlay, while the introduction is open, is what is still to ask. Read
// from the database rather than the run's copy of the agent, which is as
// it was when the turn began.
func overlay(ctx context.Context) string {
	current, err := tools.RunFrom(ctx)
	if err != nil || current.Agent() == nil {
		return ""
	}
	conversation := current.Conversation()
	if conversation == nil || conversation.Kind != models.AgentConversationMain {
		return ""
	}
	var agent *models.Agent
	var owner *models.User
	if err := current.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if agent, err = tx.GetAgent(current.Agent().ID); err != nil {
			return err
		}
		owner, err = tx.GetUser(current.Owner().ID)
		return err
	}); err != nil || agent == nil || agent.OnboardedAt != nil || agent.SpokeFirstAt == nil {
		return ""
	}
	open := []string{}
	if agent.Name == "" || agent.Name == models.AgentDefaultName {
		open = append(open, "what to call you")
	}
	if owner != nil && strings.TrimSpace(owner.Name) == "" {
		open = append(open, "what to call them")
	}
	if strings.TrimSpace(agent.Language) == "" {
		open = append(open, "which language to talk in")
	}
	if strings.TrimSpace(agent.Instructions) == "" {
		open = append(open, "what they want help with first")
	}
	if len(open) == 0 {
		return "<introduction>\nYour introduction is open and everything is answered: offer to connect a computer or a source (a mailbox only when hosted mailboxes are enabled), then call agent_profile with onboarding_done.\n</introduction>"
	}
	return "<introduction>\nYou are introducing yourself; still to ask, one at a time and only if they are willing: " + strings.Join(open, "; ") + ". Save each answer as it comes. If they want to skip it, call agent_profile with onboarding_done.\n</introduction>"
}
