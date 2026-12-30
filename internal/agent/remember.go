package agent

import (
	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"strconv"
	"strings"
)

const (
	// rememberIndexTokens is how much of the index the run is shown, so
	// it files onto a page that exists rather than making a second one
	// beside it.
	rememberIndexTokens = 3000

	// rememberPages is how many of the pages the conversation already
	// touched are shown in full.
	rememberPages = 6

	// alreadySaidCandidates is how much of a page is read back to see
	// whether it already states a sentence. The same bound the nightly
	// pass reads a page with (firstSayingIt), because the two are asking
	// the same question at either end of the night.
	alreadySaidCandidates = 500
)

// worthReading is the messages a filing run has any use for: what the
// person said and what the agent answered. A tool's call and its result
// are left out -- they are how the answer was arrived at, not what was
// learned, and they are most of the tokens.
//
// What the agent said in a turn that read the person's Health or a note in
// their Passwords is left out too (see withoutPrivateTurns).
func worthReading(messages []*models.AgentMessage) []*models.AgentMessage {
	return worthReadingIn(messages, messages)
}

// worthReadingIn is worthReading for a window of a longer conversation, the
// private turns being found in all of it (see withoutPrivateTurnsIn).
func worthReadingIn(whole, window []*models.AgentMessage) []*models.AgentMessage {
	kept := make([]*models.AgentMessage, 0, len(window))
	for _, message := range withoutSharedRecordingTurnsIn(whole, withoutPrivateTurnsIn(whole, window)) {
		switch message.Role {
		case string(llm.RoleUser), string(llm.RoleAssistant):
			if strings.TrimSpace(message.Content) != "" {
				kept = append(kept, message)
			}
		}
	}
	return kept
}

// isPrivateToolCall says whether a tool call is one of the private tools (see
// tools.IsPrivateToolCall).
func isPrivateToolCall(call models.AgentToolCall) bool {
	return tools.IsPrivateToolCall(call)
}

// withoutPrivateTurns is the messages without what the agent said, and what
// its tools answered, in any turn in which it read the person's Health or a
// note in their Passwords. A turn runs from a message of the person to the
// next one, and one call of such a tool anywhere in it makes every assistant
// and tool message of it unfit to be filed: the figures or text it read, and
// what it said about them, stay in the conversation where the person had them. What the person
// wrote is kept. The first stretch, before any message of the person, is a
// turn too: a window that starts after a mark may begin in the middle of
// one.
//
// A message the person writes while a turn runs is stored inside that
// turn, once the tool calls of its round have come back (see takeSteering),
// so it does not end the turn: it follows a tool message, or an assistant
// message that made tool calls, and the turn goes on to the agent's final
// answer. Only a message after an answer starts a turn.
func withoutPrivateTurns(messages []*models.AgentMessage) []*models.AgentMessage {
	return withoutPrivateTurnsIn(messages, messages)
}

// withoutPrivateTurnsIn is withoutPrivateTurns for a window of a longer
// conversation: whole is the conversation, and the turns are found in all of
// it, so that a window starting after the call of a private tool, or after a
// message steered into the turn, still leaves out the answer that quotes what
// the call returned.
func withoutPrivateTurnsIn(whole, window []*models.AgentMessage) []*models.AgentMessage {
	isPrivate := map[*models.AgentMessage]bool{}
	for index, found := range tools.PrivateTurns(whole) {
		if found {
			isPrivate[whole[index]] = true
		}
	}
	kept := make([]*models.AgentMessage, 0, len(window))
	for _, message := range window {
		if !isPrivate[message] || message.Role == string(llm.RoleUser) {
			kept = append(kept, message)
		}
	}
	return kept
}

// withoutSharedRecordingTurnsIn is the window without what the agent said, and
// what its tools answered, in any turn in which a tool answered with words
// from a recording another person shared (tools.SharedRecordingMarker). What
// the agent said there may be a paraphrase of the recording, which a check on
// words does not find, so the run files nothing from that turn but what the
// person wrote. The turns are found in all of the conversation, as
// withoutPrivateTurnsIn finds them.
func withoutSharedRecordingTurnsIn(whole, window []*models.AgentMessage) []*models.AgentMessage {
	isReadingRecording := map[*models.AgentMessage]bool{}
	for start := 0; start < len(whole); {
		end := start + 1
		for end < len(whole) && !isTurnStart(whole, end) {
			end++
		}
		hasSharedRecording := false
		for _, message := range whole[start:end] {
			if message.Role == string(llm.RoleTool) && strings.Contains(message.Content, tools.SharedRecordingMarker) {
				hasSharedRecording = true
				break
			}
		}
		if hasSharedRecording {
			for _, message := range whole[start:end] {
				isReadingRecording[message] = true
			}
		}
		start = end
	}
	kept := make([]*models.AgentMessage, 0, len(window))
	for _, message := range window {
		if !isReadingRecording[message] || message.Role == string(llm.RoleUser) {
			kept = append(kept, message)
		}
	}
	return kept
}

// isTurnStart says whether the message at index begins a turn (see
// tools.IsTurnStart).
func isTurnStart(messages []*models.AgentMessage, index int) bool {
	return tools.IsTurnStart(messages, index)
}

// chatName is how a run names the conversation it read. The main chat is
// shown as the main chat wherever the person sees it, and the title it
// carries is whatever it was called before it became the main chat.
func chatName(conversation *models.AgentConversation) string {
	switch {
	case conversation.Kind == models.AgentConversationMain:
		return "the main chat"
	case strings.TrimSpace(conversation.Title) == "":
		return "an untitled chat"
	}
	return strconv.Quote(conversation.Title)
}

// lessonWindowOf is every message the filing above covered, tool calls
// and results included, which the filing left out: from just after the
// previous mark, not from the first message worth filing, so commands run
// before it in the window are read; and through the results answering the
// calls of the last message read, which come after it and the next window
// would start past.
func lessonWindowOf(messages []*models.AgentMessage, previousMark string, last *models.AgentMessage) []*models.AgentMessage {
	start, end := 0, -1
	for index, message := range messages {
		if previousMark != "" && message.ID == previousMark {
			start = index + 1
		}
		if message.ID == last.ID {
			end = index
		}
	}
	if end < start {
		return nil
	}
	for end+1 < len(messages) && messages[end+1].Role == string(llm.RoleTool) {
		end++
	}
	return messages[start : end+1]
}

// kindOfPath guesses what a page is about from where it was filed.
func kindOfPath(path string) models.AgentNodeKind {
	switch strings.Split(path, "/")[0] {
	case models.PathPeople:
		return models.NodePerson
	case "organizations":
		return models.NodeOrganization
	case models.PathProjects:
		return models.NodeProject
	case models.PathPlaces:
		return models.NodePlace
	case models.PathThings:
		return models.NodeThing
	case models.PathTime:
		return models.NodePeriod
	case models.PathSelf:
		return models.NodeSelf
	}
	return models.NodeTopic
}

// nameFromSlug is a path segment as a name.
func nameFromSlug(slug string) string {
	words := strings.Split(strings.ReplaceAll(slug, "-", " "), " ")
	for index, word := range words {
		if word == "" {
			continue
		}
		runes := []rune(word)
		words[index] = strings.ToUpper(string(runes[0])) + string(runes[1:])
	}
	return strings.Join(words, " ")
}

// parseRememberAnswer reads the filing run's answer. One that is not an
// object, was cut off, or has no `facts` is not valid, and is not taken
// for an answer that found nothing: that moved the conversation's mark
// past a window nobody had read, and nothing ever came back for it.
func parseRememberAnswer(responseText string) modelAnswer[RememberAnswer] {
	return readModelAnswer[RememberAnswer](responseText, "facts")
}
