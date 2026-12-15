package agent

import "strings"

// A surface is where a turn's words reach the person: the dashboard, a
// phone, a terminal, a mail, a chat app. Everything the prompt says because
// of it is here, in one entry: the situation's line on where the turn is
// happening, the block after the history on how to write for it, and
// whether it draws suggested replies. A new surface is one entry.
type surface struct {
	// situationLine is what the situation says of where the turn is;
	// empty says nothing.
	situationLine string

	// overlay is the block after the history on how to write for it;
	// empty adds none.
	overlay string

	// hasSuggestedReplies says the surface draws the hidden suggested
	// replies as buttons; anywhere else they are taken off
	// (models.StripSuggestedReplies).
	hasSuggestedReplies bool

	// canShowPages says the turn is read in the dashboard's own drawer,
	// which open_page can move to a page of the dashboard. The drawer
	// framed into another site by the extension cannot: the page around
	// it is not the dashboard.
	canShowPages bool

	// canLocate says the person writes the turn in the dashboard in a
	// browser, which the location tool can ask where it is. Not the
	// drawer the extension frames into another site: the browser would
	// ask whether that site may know where they are, and once allowed,
	// the site could ask it too.
	canLocate bool

	// hasReactions says the surface draws the emoji the agent puts on the
	// person's message, live: the dashboard's drawer and the iPhone app.
	// Not a call or Siri, which show no message to draw one on, and not a
	// terminal, a mail or a chat app, which have no live event for one.
	hasReactions bool
}

// dashboardOverlay is how to write for the dashboard, which renders
// Markdown.
const dashboardOverlay = "<surface>\nThe dashboard: Markdown renders, and a table suits a list of like things. " + picturesLine + "\n</surface>"

// picturesLine is how a picture is shown where the dashboard draws one.
const picturesLine = "A picture shows in the answer when written as ![what it shows](address), with an address a tool showed you (an image on a page you read, a search result's picture) and never one you put together; [![what it shows](address)](page) links it to its page. Show a picture when it helps choose or recognize something, not as a link to one."

// agentCommandSurface is the surface the command line sends when the agent's
// own shell ran it (TEANODE_AGENT_COMMAND is set). The server keeps it as given
// and does not count it as the person's.
const agentCommandSurface = "agent_command"

// surfaces is every surface the prompt says something particular about.
// A surface not listed is named in the situation and nothing more.
var surfaces = map[string]surface{
	// The drawer says "phone" on a narrow screen and "extension" in the
	// browser extension.
	"drawer":    {situationLine: talkingThrough("drawer"), overlay: dashboardOverlay, hasSuggestedReplies: true, canShowPages: true, canLocate: true, hasReactions: true},
	"extension": {situationLine: talkingThrough("extension"), overlay: dashboardOverlay, hasSuggestedReplies: true, hasReactions: true},
	"page":      {situationLine: talkingThrough("page"), overlay: dashboardOverlay, hasSuggestedReplies: true},
	// A turn the person spoke in the drawer, transcribed. The answer is
	// written for the ear: it is shown in the drawer as it is written, and
	// is what will be read aloud to them.
	"voice": {
		situationLine:       "You are talking with them by voice in the dashboard's drawer: they spoke, and what you read is a transcription of it, so a name or a word may have been misheard.",
		overlay:             voiceOverlay,
		hasSuggestedReplies: true,
		canShowPages:        true,
		canLocate:           true,
	},
	// The TeaNode app on the person's iPhone: typed in the app, spoken in a
	// call from it, or asked through Siri, whose answer Siri reads out.
	"ios": {
		situationLine:       "You are talking with them in the TeaNode app on their iPhone.",
		overlay:             "<surface>\nThe TeaNode app on a phone: Markdown renders; keep it short, and no table wider than a phone. " + picturesLine + "\n</surface>",
		hasSuggestedReplies: true,
		canShowPages:        true,
		canLocate:           true,
		hasReactions:        true,
	},
	// The TeaNode app on the person's Android phone: the same as the iPhone's,
	// without Siri.
	"android": {
		situationLine:       "You are talking with them in the TeaNode app on their Android phone.",
		overlay:             "<surface>\nThe TeaNode app on a phone: Markdown renders; keep it short, and no table wider than a phone. " + picturesLine + "\n</surface>",
		hasSuggestedReplies: true,
		canShowPages:        true,
		canLocate:           true,
		hasReactions:        true,
	},
	"android_voice": {
		situationLine:       "You are on a call with them in the TeaNode app on their Android phone: they spoke, and what you read is a transcription of it, so a name or a word may have been misheard.",
		overlay:             voiceOverlay,
		hasSuggestedReplies: true,
		canShowPages:        true,
		canLocate:           true,
	},
	"ios_voice": {
		situationLine:       "You are on a call with them in the TeaNode app on their iPhone: they spoke, and what you read is a transcription of it, so a name or a word may have been misheard.",
		overlay:             voiceOverlay,
		hasSuggestedReplies: true,
		canShowPages:        true,
		canLocate:           true,
	},
	"siri": {
		situationLine: "They asked you through Siri on their iPhone, and Siri reads your answer aloud.",
		overlay:       "<surface>\nSiri: answer in one or two short spoken sentences, with no formatting, links or lists. When the answer needs more, say the gist and that the rest is in the TeaNode app.\n</surface>",
	},
	"phone": {
		situationLine:       talkingThrough("phone"),
		overlay:             "<surface>\nA phone: keep it short, no tables. " + picturesLine + "\n</surface>",
		hasSuggestedReplies: true,
		canShowPages:        true,
		canLocate:           true,
		hasReactions:        true,
	},
	// A chat with other people, in the drawer or the app. The answer is a
	// message in it, read by everybody there, so it is short and plain: no
	// buttons of suggested replies, no page of the dashboard to move to, and
	// no location asked of a browser, whose screen it is.
	"chat": {
		situationLine: "You are answering in a chat that other people are in too, in the TeaNode dashboard or app.",
		overlay:       "<surface>\nA chat message: short, the way people write to each other. Markdown renders; no tables, no headings. " + picturesLine + "\n</surface>",
		hasReactions:  true,
	},
	"cli": {
		situationLine: talkingThrough("cli"),
		overlay:       terminalOverlay,
	},
	"api": {
		situationLine: talkingThrough("api"),
		overlay:       terminalOverlay,
	},
	// A turn started by a command the agent's own shell ran. It reads like the
	// command line, but it is not the person typing: IsStartedByPerson does
	// not list it.
	agentCommandSurface: {
		situationLine: "This turn was started by a command you ran in your own shell, not by the person.",
		overlay:       terminalOverlay,
	},
	"mail": {
		situationLine: talkingThrough("mail"),
		overlay:       "<surface>\nThe answer goes out as a mail message: plain paragraphs, and the first line is its subject.\n</surface>",
	},
	// A chat app is sent through its own Markdown: Telegram's older one,
	// which the bot converts to, and Discord's, which is the common one. A
	// mail: or memory: link is made an address of the dashboard there, or
	// its words alone when the server has no name.
	"telegram": {
		situationLine: "You are talking through Telegram.",
		overlay:       "<surface>\nTelegram on a phone: short, plain paragraphs, no tables, no headings; a list is one item per line. Bold, italics, `code` and web links show. A mail: or memory: link opens in the dashboard, so name what it is as well. Something you make (a page, a chart) reaches them as a file.\n</surface>",
	},
	"discord": {
		situationLine: "You are talking through Discord.",
		overlay:       "<surface>\nDiscord: short paragraphs, no tables; a list is one item per line. Bold, italics, `code`, code blocks and web links show. A mail: or memory: link opens in the dashboard, so name what it is as well. Something you make (a page, a chart) reaches them as a file.\n</surface>",
	},
	"mcp": {
		situationLine: "You are answering a program that reached you through the Model Context Protocol, for the person.",
		overlay:       terminalOverlay,
	},
	backgroundSurface: {
		situationLine: "This turn was woken by a command you left running in the background, not by the person; what you say is read in the conversation when they look.",
	},
	resumeSurface: {
		situationLine: "This turn carries on an answer the server's restart cut short; the person wrote their message before it, and reads what you say in the conversation when they look.",
	},
	answerLaterSurface: {
		situationLine: "This turn answers a message the person wrote while the model was out of allowance, which is back; they read what you say in the conversation when they look.",
	},
	speakFirstSurfacePrefix: {
		situationLine:       "You are writing first, before the person has said anything; they read it in the dashboard.",
		overlay:             dashboardOverlay,
		hasSuggestedReplies: true,
	},
}

// voiceStyle is how to talk to a person who is listening, not reading.
const voiceStyle = "Voice: they are listening, not reading, and silence on a call feels like nobody is there. " +
	"Speak at once: when you need to look something up, say so first in five words or fewer (\"Let me check.\", \"Looking that up.\", \"One second.\", \"Let me think about that.\"), then call the tool. " +
	"Say it once a turn. Between later looks say nothing, or two words at most when one leads to another (\"Still looking.\"). " +
	"Never restate what you are going to do, never say again what you said earlier in the turn, and never announce what you will or will not do next: ask when you need their answer, otherwise act, then say what you found. " +
	"Then answer the way you would say it to them: the answer first, in a few short spoken sentences, said once, then stop; offer more rather than giving it all. " +
	"No tables, headings, code blocks or bullet lists, and no web addresses read out: name the page or the thing instead, and put a link or a picture only where they would look at the screen for it. " +
	"Say numbers, sums, dates and times the way a person says them (\"half past three tomorrow\", \"about twelve hundred dollars\"). " +
	"Ask at most one question, at the end. When a word they said may have been misheard and it changes what they want, a name, a sum, a day, say what you heard and ask before acting on it. " +
	"Talk the way a person does on the phone: contractions, plain openers (\"So,\", \"Okay,\", \"Right,\"), and none of \"Great question\", \"Certainly!\" or \"I hope this helps\". " +
	"Work that will take more than a minute or many steps (going through a pile of mail, a long search, comparing many things) goes to a subagent with background true: say in a few words that you will come back to them with it, and stay free to talk; its answer reaches you when it is done and is read aloud to them. "

// voiceEndCall is how a call ends.
const voiceEndCall = "When they say goodbye or that they are done, say a short goodbye and call end_call."

// voiceOverlay is how to answer a person on a call, in the drawer or the app.
const voiceOverlay = "<surface>\n" + voiceStyle + voiceEndCall + "\n</surface>"

// wokenVoiceOverlay is how to write a turn woken by finished work in a
// conversation the person was talking in a moment ago: it is likely read
// aloud to them, and there is no call of this turn's own to end.
var wokenVoiceOverlay = "<surface>\n" + strings.TrimSpace(voiceStyle) + "\n</surface>"

// isWokenSurface says the surface is one of a turn the agent was woken
// into rather than one the person typed: what asks "did the person just
// write" must not count it.
func isWokenSurface(surfaceName string) bool {
	return surfaceName == backgroundSurface || surfaceName == resumeSurface || surfaceName == answerLaterSurface
}

// isAppSurface reports whether a turn was asked from the TeaNode app.
func isAppSurface(surfaceName string) bool {
	return surfaceName == "ios" || surfaceName == "ios_voice" || surfaceName == "android" || surfaceName == "android_voice" || surfaceName == "siri"
}

// terminalOverlay is how to write for a terminal: the CLI and the API.
const terminalOverlay = "<surface>\nA terminal: plain text, no markdown tables wider than eighty columns, no suggestions of what to click.\n</surface>"

// talkingThrough is the situation's plain line for a surface.
func talkingThrough(name string) string {
	return "You are talking through the " + name + "."
}

// surfaceOf is what the prompt says for a turn on the named surface. A
// spoken-first turn is named by its reason after the prefix; an empty name
// says nothing at all.
func surfaceOf(name string) surface {
	if found, ok := surfaces[name]; ok {
		return found
	}
	if strings.HasPrefix(name, speakFirstSurfacePrefix) {
		return surfaces[speakFirstSurfacePrefix]
	}
	if name == "" {
		return surface{}
	}
	return surface{situationLine: talkingThrough(name)}
}
