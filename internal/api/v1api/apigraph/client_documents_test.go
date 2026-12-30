package apigraph

import (
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/parser"
	"github.com/graphql-go/graphql/language/source"

	"github.com/ziyan/teanode/internal/agent/tools/mailbox"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/client"
)

// The command line's queries are written by hand, and the schema is derived
// from Go types by reflection. Nothing connected the two, so renaming a
// field or an argument on the server broke a command silently, in somebody's
// terminal rather than here. Every document the client sends is validated
// against the schema the server builds.
//
// A document is added to this list by name, so that writing one and
// forgetting to check it is a failure of this test rather than a silence.
func TestClientDocumentsMatchTheSchema(test *testing.T) {
	test.Parallel()

	component, err := New(nil, nil, nil, nil, nil, nil, nil, nil, nil, &api.Settings{})
	if err != nil {
		test.Fatalf("the schema does not build: %s", err)
	}
	schema := component.(*graph).schema

	documents := map[string]string{
		"ListHealthTypes":                     client.DocumentListHealthTypes,
		"ReadHealthSummary":                   client.DocumentReadHealthSummary,
		"ListHealthSamples":                   client.DocumentListHealthSamples,
		"StorageUsage":                        client.DocumentStorageUsage,
		"ReadHealthRoute":                     client.DocumentReadHealthRoute,
		"ReadHealthSettings":                  client.DocumentReadHealthSettings,
		"the agent reading the Health switch": client.DocumentReadHealthAgentSwitch,
		"UpdateHealthSettings":                client.DocumentUpdateHealthSettings,
		"EraseHealthData":                     client.DocumentEraseHealthData,
		"ListHealthShares":                    client.DocumentListHealthShares,
		"SetHealthShare":                      client.DocumentSetHealthShare,
		"ReadPasswordsSetup":                  client.DocumentReadPasswordsSetup,
		"SetUpPasswords":                      client.DocumentSetUpPasswords,
		"UnlockPasswords":                     client.DocumentUnlockPasswords,
		"ChangePasswordsPassphrase":           client.DocumentChangePasswordsPassphrase,
		"ReplacePasswordsRecoveryKey":         client.DocumentReplacePasswordsRecoveryKey,
		"UpdatePasswordsSettings":             client.DocumentUpdatePasswordsSettings,
		"ErasePasswords":                      client.DocumentErasePasswords,
		"ListPasswordItems":                   client.DocumentListPasswordItems,
		"ListPasswordRecipients":              client.DocumentListPasswordRecipients,
		"ListWaitingPasswordShares":           client.DocumentListWaitingPasswordShares,
		"ReadPasswordsAgentKey":               client.DocumentReadPasswordsAgentKey,
		"SavePasswordItem":                    client.DocumentSavePasswordItem,
		"DeletePasswordItem":                  client.DocumentDeletePasswordItem,
		"RestorePasswordItem":                 client.DocumentRestorePasswordItem,
		"ListPasswordItemVersions":            client.DocumentListPasswordItemVersions,
		"RestorePasswordItemVersion":          client.DocumentRestorePasswordItemVersion,
		"PurgePasswordItem":                   client.DocumentPurgePasswordItem,
		"SetPasswordItemShares":               client.DocumentSetPasswordItemShares,
		"AddPasswordShareKeys":                client.DocumentAddPasswordShareKeys,
		"SetPasswordItemUsableByAgent":        client.DocumentSetPasswordItemUsableByAgent,
		"RekeyPasswordItem":                   client.DocumentRekeyPasswordItem,
		"GetDeviceSetupCapabilities":          client.DocumentDeviceSetupCapabilities,
		"CreateDeviceSetupProfile":            client.DocumentCreateDeviceSetupProfile,

		"ListAgentFeed":             client.DocumentListAgentFeed,
		"ListAgentFeedStack":        client.DocumentListAgentFeedStack,
		"GetAgentFeedItem":          client.DocumentGetAgentFeedItem,
		"ChooseAgentFeedItem":       client.DocumentChooseAgentFeedItem,
		"LikeAgentFeedItem":         client.DocumentLikeAgentFeedItem,
		"ShowLessLikeAgentFeedItem": client.DocumentShowLessLikeAgentFeedItem,
		"DismissAgentFeedItems":     client.DocumentDismissAgentFeedItems,
		"RestoreAgentFeedItems":     client.DocumentRestoreAgentFeedItems,
		"ResolveAgentFeedItem":      client.DocumentResolveAgentFeedItem,
		"UnresolveAgentFeedItem":    client.DocumentUnresolveAgentFeedItem,
		"MarkAgentFeedRead":         client.DocumentMarkAgentFeedRead,
		"DiscussAgentFeedItem":      client.DocumentDiscussAgentFeedItem,
		"PostAgentFeedItem":         client.DocumentPostAgentFeedItem,

		"ListMailboxes":          client.DocumentListMailboxes,
		"ListAllMailboxes":       client.DocumentListAllMailboxes,
		"CreateMailboxFolder":    client.DocumentCreateMailboxFolder,
		"UpdateMailboxFolder":    client.DocumentUpdateMailboxFolder,
		"SetMailboxFolderPinned": client.DocumentSetMailboxFolderPinned,
		"DeleteMailboxFolder":    client.DocumentDeleteMailboxFolder,
		"UpdateMailbox":          client.DocumentUpdateMailbox,
		"TestMailboxRules":       client.DocumentTestMailboxRules,
		"ApplyMailboxRules":      client.DocumentApplyMailboxRules,
		"ListAddressBooks":       client.DocumentListAddressBooks,
		"ListContacts":           client.DocumentListContacts,
		"GetContact":             client.DocumentGetContact,
		"SaveContact":            client.DocumentSaveContact,
		"DeleteContact":          client.DocumentDeleteContact,
		"RemoveContactPicture":   client.DocumentRemoveContactPicture,
		"SetContactAccount":      client.DocumentSetContactAccount,

		"ListReachableAddressBooks": client.DocumentListReachableAddressBooks,
		"CreateCircleAddressBook":   client.DocumentCreateCircleAddressBook,
		"SaveAddressBook":           client.DocumentSaveAddressBook,
		"DeleteCircleAddressBook":   client.DocumentDeleteCircleAddressBook,

		"ListContactAccountSuggestions": client.DocumentListContactAccountSuggestions,
		"ListMailboxAppPasswords":       client.DocumentListMailboxAppPasswords,
		"CreateMailboxAppPassword":      client.DocumentCreateMailboxAppPassword,
		"DeleteMailboxAppPassword":      client.DocumentDeleteMailboxAppPassword,
		"GetMailProgramSettings":        client.DocumentGetMailProgramSettings,

		"ListMailboxItems":     client.DocumentListMailboxItems,
		"GetMailboxItem":       client.DocumentGetMailboxItem,
		"GetMailboxThread":     client.DocumentGetMailboxThread,
		"MoveMailboxItems":     client.DocumentMoveMailboxItems,
		"SetMailboxItemFlags":  client.DocumentSetMailboxItemFlags,
		"ReportMailboxJunk":    client.DocumentReportMailboxJunk,
		"SendMailboxMessage":   client.DocumentSendMailboxMessage,
		"SaveMailboxDraft":     client.DocumentSaveMailboxDraft,
		"GetMailInvitation":    client.DocumentGetMailInvitation,
		"AnswerMailInvitation": client.DocumentAnswerMailInvitation,

		// And the agent's reading and answering of the same invitations.
		"the agent reading an invitation":   mailbox.DocumentGetInvitation,
		"the agent answering an invitation": mailbox.DocumentAnswerInvitation,
		"ListGroups":                        client.DocumentListGroups,
		"CreateGroup":                       client.DocumentCreateGroup,
		"UpdateGroup":                       client.DocumentUpdateGroup,
		"DeleteGroup":                       client.DocumentDeleteGroup,
		"ListRoles":                         client.DocumentListRoles,
		"ListPermissions":                   client.DocumentListPermissions,
		"CreateRole":                        client.DocumentCreateRole,
		"UpdateRole":                        client.DocumentUpdateRole,
		"DeleteRole":                        client.DocumentDeleteRole,
		"ListAuditEvents":                   client.DocumentListAuditEvents,

		// The agent's own, which the three surfaces reach the same way:
		// what a source is, what a question would carry, and the task
		// list a conversation keeps.
		"ListAgentKnowledgeSources":       client.DocumentListAgentKnowledgeSources,
		"SaveAgentKnowledgeSource":        client.DocumentSaveAgentKnowledgeSource,
		"ListAgentSourceTypes":            client.DocumentListAgentSourceTypes,
		"SearchAgentSourceTypes":          client.DocumentSearchAgentSourceTypes,
		"InstallAgentSourceType":          client.DocumentInstallAgentSourceType,
		"AddLocalAgentSourceType":         client.DocumentAddLocalAgentSourceType,
		"RemoveAgentSourceType":           client.DocumentRemoveAgentSourceType,
		"ListAgentKnowledgeSourceSecrets": client.DocumentListAgentKnowledgeSourceSecrets,
		"SetAgentKnowledgeSourceSecret":   client.DocumentSetAgentKnowledgeSourceSecret,
		"ReadAgentTab":                    client.DocumentReadAgentTab,
		"HandBackAgentTab":                client.DocumentHandBackAgentTab,
		"ClearAgentKnowledgeSourceSecret": client.DocumentClearAgentKnowledgeSourceSecret,
		"SearchAgentDocuments":            client.DocumentSearchAgentDocuments,
		"SearchAgentGraph":                client.DocumentSearchAgentGraph,
		"ReadAgentDocument":               client.DocumentReadAgentDocument,
		"RecallAgentMemory":               client.DocumentRecallAgentMemory,
		"EvaluateAgentAnswer":             client.DocumentEvaluateAgentAnswer,
		"SpeakFirstNow":                   client.DocumentSpeakFirstNow,
		"ListAgentEvaluationQuestions":    client.DocumentListAgentEvaluationQuestions,
		"ImportAgentEvaluationQuestions":  client.DocumentImportAgentEvaluationQuestions,
		"ListAgentEvaluationRuns":         client.DocumentListAgentEvaluationRuns,
		"EvaluateAgentMemoryNow":          client.DocumentEvaluateAgentMemoryNow,
		"ReadAgentConversation":           client.DocumentReadAgentConversation,
		// The agent's own documents, which the command line sends for the
		// same things the drawer and the dashboard do.
		"ListAgentConversations": client.DocumentListAgentConversations,
		"ListReminders":          client.DocumentListReminders,
		// A calendar shared at a level, a circle's own, and when several
		// people are free together.
		"ListCalendars":        client.DocumentListCalendars,
		"ListCalendarEvents":   client.DocumentListCalendarEvents,
		"ListCalendarShares":   client.DocumentListCalendarShares,
		"ShareCalendar":        client.DocumentShareCalendar,
		"UnshareCalendar":      client.DocumentUnshareCalendar,
		"CreateCircleCalendar": client.DocumentCreateCircleCalendar,
		"DeleteCircleCalendar": client.DocumentDeleteCircleCalendar,
		"ListCalendarFreeBusy": client.DocumentListCalendarFreeBusy,
		// Pages of the agent's memory shared with other people, and what
		// they shared.
		"ListAgentPageShares":     client.DocumentListAgentPageShares,
		"ShareAgentPage":          client.DocumentShareAgentPage,
		"UnshareAgentPage":        client.DocumentUnshareAgentPage,
		"PreviewAgentPageShare":   client.DocumentPreviewAgentPageShare,
		"ListSharedAgentPages":    client.DocumentListSharedAgentPages,
		"SearchSharedAgentPages":  client.DocumentSearchSharedAgentPages,
		"ReadSharedAgentPage":     client.DocumentReadSharedAgentPage,
		"SaveReminder":            client.DocumentSaveReminder,
		"SetReminderDone":         client.DocumentSetReminderDone,
		"DeleteReminder":          client.DocumentDeleteReminder,
		"ListNotes":               client.DocumentListNotes,
		"GetNote":                 client.DocumentGetNote,
		"SaveNote":                client.DocumentSaveNote,
		"DeleteNote":              client.DocumentDeleteNote,
		"UpdateAgentConversation": client.DocumentUpdateAgentConversation,
		"ListAgentIdeas":          client.DocumentListAgentIdeas,
		"ListAgentIdeaHeadlines":  client.DocumentListAgentIdeaHeadlines,
		"ProposeAgentIdea":        client.DocumentProposeAgentIdea,
		"StartAgentIdea":          client.DocumentStartAgentIdea,
		"SetAgentIdeaStatus":      client.DocumentSetAgentIdeaStatus,
		// The coding sessions as a team.
		"GetCodingTeam":          client.DocumentGetCodingTeam,
		"GetCodingProject":       client.DocumentGetCodingProject,
		"ListCodingQuestions":    client.DocumentListCodingQuestions,
		"ListCodingPrompts":      client.DocumentListCodingPrompts,
		"SaveCodingProject":      client.DocumentSaveCodingProject,
		"DeleteCodingProject":    client.DocumentDeleteCodingProject,
		"OrderCodingProjects":    client.DocumentOrderCodingProjects,
		"PublishCodingFacts":     client.DocumentPublishCodingFacts,
		"AskCodingQuestion":      client.DocumentAskCodingQuestion,
		"AnswerCodingQuestion":   client.DocumentAnswerCodingQuestion,
		"PostponeCodingQuestion": client.DocumentPostponeCodingQuestion,
		"WithdrawCodingQuestion": client.DocumentWithdrawCodingQuestion,
		"AssignCodingWork":       client.DocumentAssignCodingWork,
		"OpenCodingSession":      client.DocumentOpenCodingSession,
		"RetireCodingSession":    client.DocumentRetireCodingSession,
		"CancelCodingAssignment": client.DocumentCancelCodingAssignment,
		"WatchCodingTeam":        client.DocumentWatchCodingTeam,
		"ReportCodingProgress":   client.DocumentReportCodingProgress,
		"AskCodingLead":          client.DocumentAskCodingLead,
		// The agent and its settings, alerts' switch and night among them.
		"ReadAgent":         client.DocumentReadAgent,
		"UpdateAgent":       client.DocumentUpdateAgent,
		"GrantAgentMailbox": client.DocumentGrantAgentMailbox,
		// What the agent told the person unasked, and what they muted.
		"ListAgentAlerts":     client.DocumentListAgentAlerts,
		"ListAgentAlertMutes": client.DocumentListAgentAlertMutes,
		"MuteAgentAlert":      client.DocumentMuteAgentAlert,
		"UnmuteAgentAlert":    client.DocumentUnmuteAgentAlert,
		// What the agent follows from mail, and what the person asks of it.
		"ListAgentFollowUps": client.DocumentListAgentFollowUps,
		"StopAgentFollowUp":  client.DocumentStopAgentFollowUp,
		"AddAgentFollowUp":   client.DocumentAddAgentFollowUp,
		// The look back over past mail, run again on demand.
		"BackfillAgentFollowUps": client.DocumentBackfillAgentFollowUps,
		"ListAgentRuns":          client.DocumentListAgentRuns,
		"ListAllAgentRuns":       client.DocumentListAllAgentRuns,
		"ListFailedAgentTurns":   client.DocumentListFailedAgentTurns,
		"StopAgentRun":           client.DocumentStopAgentRun,
		"SaveAgentNode":          client.DocumentSaveAgentNode,
		// Goals, on set times or at their own pace.
		"ListAgentGoals":    client.DocumentListAgentGoals,
		"GetAgentGoal":      client.DocumentGetAgentGoal,
		"StartAgentGoal":    client.DocumentStartAgentGoal,
		"UpdateAgentGoal":   client.DocumentUpdateAgentGoal,
		"RunAgentGoal":      client.DocumentRunAgentGoal,
		"TellAgentGoal":     client.DocumentTellAgentGoal,
		"SetAgentGoalState": client.DocumentSetAgentGoalState,
		// A page read on its own carries its overview, the night's record
		// counts the overviews written, and a person can ask for one again.
		"AgentGraphPage": client.DocumentAgentGraphPage,
		// A page's links to the person's own records, both directions.
		"ListAgentRecordLinks":  client.DocumentListAgentRecordLinks,
		"ReadRecordMemoryLinks": client.DocumentReadRecordMemoryLinks,
		"LinkAgentRecord":       client.DocumentLinkAgentRecord,
		"UnlinkAgentRecord":     client.DocumentUnlinkAgentRecord,
		"ConfirmAgentRecord":    client.DocumentConfirmAgentRecord,
		"SetAgentNodeContact":   client.DocumentSetAgentNodeContact,
		"ListAgentDreams":       client.DocumentListAgentDreams,
		"RewriteAgentOverview":  client.DocumentRewriteAgentOverview,
		// What the agent's shell left running on the person's computers.
		"ListAgentBackgroundCommands": client.DocumentListAgentBackgroundCommands,
		"ReadAgentBackgroundCommand":  client.DocumentReadAgentBackgroundCommand,
		"StopAgentBackgroundCommand":  client.DocumentStopAgentBackgroundCommand,
		"ListAgentHerdrSessions":      client.DocumentListAgentHerdrSessions,
		"ReadAgentHerdrSession":       client.DocumentReadAgentHerdrSession,
		"ReadAgentHerdrSubagents":     client.DocumentReadAgentHerdrSubagents,
		"ReadAgentHerdrScreen":        client.DocumentReadAgentHerdrScreen,
		"SendAgentHerdrSession":       client.DocumentSendAgentHerdrSession,
		"WaitAgentHerdrSession":       client.DocumentWaitAgentHerdrSession,
		"AnswerAgentHerdrQuestion":    client.DocumentAnswerAgentHerdrQuestion,
		"WatchAgentHerdrSession":      client.DocumentWatchAgentHerdrSession,
		"SetUpAgentHerdrHooks":        client.DocumentSetUpAgentHerdrHooks,
		"OpenAgentHerdrSession":       client.DocumentOpenAgentHerdrSession,
		"InterruptAgentHerdrSession":  client.DocumentInterruptAgentHerdrSession,
		"PressAgentHerdrKeys":         client.DocumentPressAgentHerdrKeys,
		"CloseAgentHerdrSession":      client.DocumentCloseAgentHerdrSession,
		"FocusAgentHerdrSession":      client.DocumentFocusAgentHerdrSession,
		// The surveys and subagents it did not wait for, and the survey the
		// command line starts and waits for by asking.
		"StartAgentSurvey":        client.DocumentStartAgentSurvey,
		"ListAgentBackgroundWork": client.DocumentListAgentBackgroundWork,
		"GetAgentBackgroundWork":  client.DocumentGetAgentBackgroundWork,
		"StopAgentBackgroundWork": client.DocumentStopAgentBackgroundWork,
		// Every settings section, the agent's model slots among them.
		"GetSettings": client.DocumentGetSettings,
		// What syncing, switching and deleting a finance source send.
		"SyncAgentKnowledgeSource":   client.DocumentSyncAgentKnowledgeSource,
		"ReadAgentCodingContext":     client.DocumentReadAgentCodingContext,
		"RecallAgentCodingMemory":    client.DocumentRecallAgentCodingMemory,
		"CaptureAgentCodingSession":  client.DocumentCaptureAgentCodingSession,
		"DeleteAgentKnowledgeSource": client.DocumentDeleteAgentKnowledgeSource,
	}
	// The finance area, one document per operation, which teanode finance
	// and the finance tool both send.
	for name, document := range client.FinanceDocuments {
		documents[name] = document
	}
	// Sharing a finance account, which the finance tool has no part in.
	for name, document := range client.FinanceShareDocuments {
		documents[name] = document
	}

	for name, document := range documents {
		parsed, err := parser.Parse(parser.ParseParams{Source: source.NewSource(&source.Source{Body: []byte(document), Name: name})})
		if err != nil {
			test.Errorf("%s does not parse: %s", name, err)
			continue
		}
		validation := graphql.ValidateDocument(&schema, parsed, nil)
		if validation.IsValid {
			continue
		}
		for _, failure := range validation.Errors {
			test.Errorf("%s is not valid against the schema: %s", name, failure.Message)
		}
	}
}

// The dashboard's own documents are TypeScript and cannot be checked the way
// the client's are, so the names they depend on are checked here instead.
//
// This exists because of a real failure: an input type declared in Go as
// AddressInput reached the schema as AddressInputInput -- the generator
// appends "Input" to an input type's name -- and every document that named
// AddressInput was refused. Nothing caught it, because the only documents
// naming it were in a .tsx file, and saving a contact from the dashboard was
// broken until somebody pressed the button.
func TestTheSchemaHasWhatTheDashboardNames(test *testing.T) {
	test.Parallel()

	component, err := New(nil, nil, nil, nil, nil, nil, nil, nil, nil, &api.Settings{})
	if err != nil {
		test.Fatalf("the schema does not build: %s", err)
	}
	schema := component.(*graph).schema

	// One document per shape the contacts pages send, written as they write
	// it. A name that stops existing fails here rather than in a browser.
	for name, document := range map[string]string{
		"the address books": `query { ListAddressBooks { id name description contacts } }`,
		"the contact list": `query ($addressBookId: String!, $query: String, $first: Int) {
  ListContacts(addressBookId: $addressBookId, query: $query, first: $first) {
    id uid name organization emails phones hasPhoto addresses { written }
  }
}`,
		"one contact": `query ($id: String!) {
  GetContact(id: $id) {
    id name organization emails phones note hasPhoto
    addresses { street locality region postalCode country }
  }
}`,
		"saving a contact": `mutation ($addressBookId: String!, $id: String, $name: String, $organization: String,
          $emails: [String!], $phones: [String!], $note: String, $addresses: [AddressInput!]) {
  SaveContact(addressBookId: $addressBookId, id: $id, name: $name, organization: $organization,
              emails: $emails, phones: $phones, note: $note, addresses: $addresses) { id name }
}`,
		"forgetting one": `mutation ($id: String!) { DeleteContact(id: $id) }`,

		// And one per shape the calendar page sends.
		"the calendars": `query { ListCalendars { id name description colour timezone events } }`,
		"where a device connects": `query {
  GetMailProgramSettings { imapHost imapPort imapsPort submissionHost submissionPort davHost }
}`,
		"what is on": `query ($calendarId: String!, $from: String!, $until: String!) {
  ListCalendarEvents(calendarId: $calendarId, from: $from, until: $until) {
    id calendarId uid summary location startsAt endsAt allDay recurring occurrence status
  }
}`,
		"one event": `query ($calendarId: String!, $id: String!) {
  GetCalendarEvent(calendarId: $calendarId, id: $id) {
    id uid etag summary location description startsAt endsAt allDay
    recurring recurrence status timezone organizer attendees { address name participation role }
  }
}`,
		"saving an event": `mutation ($calendarId: String!, $id: String, $summary: String, $location: String,
          $description: String, $startsAt: String, $endsAt: String, $allDay: Boolean,
          $timezone: String, $recurrence: String, $status: String, $attendees: [String!]) {
  SaveCalendarEvent(calendarId: $calendarId, id: $id, summary: $summary, location: $location,
                    description: $description, startsAt: $startsAt, endsAt: $endsAt, allDay: $allDay,
                    timezone: $timezone, recurrence: $recurrence, status: $status,
                    attendees: $attendees) { id uid summary }
}`,
		"taking one away": `mutation ($calendarId: String!, $id: String!) {
  DeleteCalendarEvent(calendarId: $calendarId, id: $id)
}`,
		"renaming a calendar": `mutation ($id: String!, $name: String, $colour: String, $timezone: String) {
  SaveCalendar(id: $id, name: $name, colour: $colour, timezone: $timezone) { id name colour timezone }
}`,

		// And the invitation card in the reader.
		"the invitation on a message": `query ($itemId: String!) {
  GetMailInvitation(itemId: $itemId) {
    id status method uid because summary location startsAt endsAt allDay cancelled
    organizer participation calendarId eventId
    attendees { address name participation role }
  }
}`,
		"retrying an answer": `mutation ($requestId: String!, $itemId: String!, $answer: String!) {
  AnswerMailInvitation(requestId: $requestId, itemId: $itemId, answer: $answer) { id participation }
}`,
		"answering one": `mutation ($itemId: String!, $answer: String!) {
  AnswerMailInvitation(itemId: $itemId, answer: $answer) { id participation cancelled }
}`,

		// And the Alerts card's Following list, its Stop, and the mute of a
		// kind of follow-up.
		"the followed": `query {
  ListAgentFollowUps(isOpenOnly: true) { id followUpKind followUpTitle payee carrier amount currencyCode trackingNumber dueOn place followUpState }
}`,
		"stopping a follow-up": `mutation ($followUpId: String!) { StopAgentFollowUp(followUpId: $followUpId) { id followUpState } }`,
		"muting a kind of follow-up": `mutation ($muteTarget: String) {
  MuteAgentAlert(muteScope: "kind", muteTarget: $muteTarget) { id muteScope muteTarget }
}`,

		// And the Accounts section's rename and delete of an imported account.
		"renaming an imported account": `mutation ($financeAccountId: String!, $accountName: String, $accountMask: String) {
  RenameStatementAccount(financeAccountId: $financeAccountId, accountName: $accountName, accountMask: $accountMask) { id accountName accountMask }
}`,
		"deleting an imported account": `mutation ($financeAccountId: String!) {
  DeleteStatementAccount(financeAccountId: $financeAccountId) { financeAccountId deletedTransactionCount deletedAssetCount }
}`,
	} {
		parsed, err := parser.Parse(parser.ParseParams{
			Source: source.NewSource(&source.Source{Body: []byte(document), Name: name}),
		})
		if err != nil {
			test.Errorf("the document for %s does not parse: %s", name, err)
			continue
		}
		validation := graphql.ValidateDocument(&schema, parsed, nil)
		for _, failure := range validation.Errors {
			test.Errorf("the document for %s does not match the schema: %s", name, failure.Message)
		}
	}
}
