package models

import (
	"strings"
	"unicode"

	"github.com/ziyan/teanode/internal/util/emoji"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// GoalEmojiMaximumBytes is the most bytes a goal's emoji takes: one emoji, as
// a person sees it, however many code points a flag, a skin tone or a family
// joins into it.
const GoalEmojiMaximumBytes = 32

// DefaultGoalEmoji is what a goal is marked with when no keyword of its words
// says better.
const DefaultGoalEmoji = "🎯"

// ValidateGoalEmoji says why a text cannot be a goal's emoji, or nil when it
// is exactly one emoji. An empty one is refused here: it means "choose one
// for me", which the caller decides before asking.
func ValidateGoalEmoji(goalEmoji string) error {
	if goalEmoji == "" {
		return errorprefix.Errorf("models: a goal's emoji is one emoji, and this is empty")
	}
	if len(goalEmoji) > GoalEmojiMaximumBytes {
		return errorprefix.Errorf("models: a goal's emoji is at most %d bytes", GoalEmojiMaximumBytes)
	}
	found, err := emoji.Split(goalEmoji)
	if err != nil {
		return errorprefix.Errorf("models: a goal's emoji is emoji and nothing else, and %q is not", goalEmoji)
	}
	if len(found) != 1 {
		return errorprefix.Errorf("models: a goal's emoji is one emoji, and %q is %d", goalEmoji, len(found))
	}
	return nil
}

// goalEmojiKeyword is a group of word beginnings and the emoji they call for.
// A word matches a beginning of goalEmojiStemLeast letters or more when it
// starts with it, and a shorter one only as itself or with a plain ending
// (see isGoalEmojiStemOf), so "car" is not found in "card" nor "read" in
// "ready".
type goalEmojiKeyword struct {
	goalEmoji string
	stems     []string
}

// goalEmojiKeywords is read in order, so a more specific group comes before
// a broader one.
var goalEmojiKeywords = []goalEmojiKeyword{
	{"📬", []string{"mail", "inbox", "email", "newsletter", "unsubscribe"}},
	{"🧾", []string{"invoice", "receipt", "bill", "expense", "refund"}},
	{"💰", []string{"budget", "money", "saving", "spend", "financ", "bank", "invest", "stock", "tax", "price", "pay"}},
	{"✈️", []string{"flight", "trip", "travel", "vacation", "holiday", "hotel", "airport", "itinerary"}},
	{"🛒", []string{"shop", "grocer", "buy", "order", "purchase", "deal", "sale"}},
	{"🩺", []string{"health", "doctor", "medic", "dentist", "appointment", "checkup", "symptom", "vaccin"}},
	{"🏃", []string{"run", "marathon", "workout", "exercise", "fitness", "gym", "walk", "steps", "swim"}},
	{"🥗", []string{"diet", "meal", "recipe", "cook", "nutrition", "eat", "dinner", "lunch"}},
	{"😴", []string{"sleep", "bedtime", "nap"}},
	{"🏠", []string{"home", "house", "apartment", "rent", "mortgage", "repair", "garden", "chore", "clean"}},
	{"👪", []string{"family", "kid", "child", "school", "baby", "parent", "birthday", "daycare"}},
	{"🐾", []string{"pet", "dog", "cat", "vet"}},
	{"📚", []string{"read", "book", "study", "learn", "course", "lesson", "language", "homework"}},
	{"🎬", []string{"movie", "film", "show", "episode", "watch", "stream"}},
	{"🎶", []string{"music", "song", "concert", "album", "playlist", "band"}},
	{"🎟️", []string{"event", "ticket", "festival", "market", "weekend", "party"}},
	{"🗓️", []string{"calendar", "schedule", "meeting", "agenda", "deadline", "remind"}},
	{"💼", []string{"work", "job", "career", "client", "project", "interview", "resume", "office"}},
	{"📊", []string{"report", "metric", "dashboard", "stats", "analytics", "track", "monitor"}},
	{"📰", []string{"news", "headline", "article", "press"}},
	{"☀️", []string{"weather", "forecast", "rain", "snow", "temperature"}},
	{"🚗", []string{"car", "drive", "commute", "traffic", "parking"}},
	{"📄", []string{"paperwork", "document", "form", "passport", "license", "contract", "renew", "file"}},
	{"🔧", []string{"fix", "bug", "update", "install", "upgrade", "server", "backup", "code", "deploy"}},
	{"📸", []string{"photo", "picture", "album", "camera", "video"}},
	{"🎁", []string{"gift", "present", "surprise"}},
	{"🔍", []string{"research", "search", "find", "look", "compare", "explore"}},
}

// PickGoalEmoji chooses an emoji for a goal from its words, with no model
// involved: the first group of keywords, in the table's order, that the title
// has a word of, else the first that the description has, else the default.
// It is pure: the same words always give the same emoji.
func PickGoalEmoji(goalTitle, goalDescription string) string {
	for _, words := range []string{goalTitle, goalDescription} {
		found := goalEmojiWords(words)
		for _, keyword := range goalEmojiKeywords {
			for _, word := range found {
				for _, stem := range keyword.stems {
					if isGoalEmojiStemOf(stem, word) {
						return keyword.goalEmoji
					}
				}
			}
		}
	}
	return DefaultGoalEmoji
}

// goalEmojiStemLeast is the shortest beginning matched at the start of any
// word; a shorter one is too likely to begin an unrelated word.
const goalEmojiStemLeast = 5

// isGoalEmojiStemOf says whether a word is one a keyword's beginning calls
// for: any word it begins when it is long enough, else the word itself or
// the word with a plain ending (trips, shopping, cooked).
func isGoalEmojiStemOf(stem, word string) bool {
	if len(stem) >= goalEmojiStemLeast {
		return strings.HasPrefix(word, stem)
	}
	if word == stem {
		return true
	}
	ending, isStem := strings.CutPrefix(word, stem)
	if !isStem {
		return false
	}
	// A doubled last letter before the ending, as in shopping or running.
	if len(ending) > 1 && ending[0] == stem[len(stem)-1] {
		ending = ending[1:]
	}
	switch ending {
	case "s", "es", "ing", "ed", "er", "ers":
		return true
	}
	return false
}

// goalEmojiWords is the lowercase words of a text, split at anything that is
// not a letter or a digit.
func goalEmojiWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(character rune) bool {
		return !unicode.IsLetter(character) && !unicode.IsDigit(character)
	})
}

// GoalEmojiOrPicked is the emoji a goal shows: the one it was given, or, for
// a goal with none, the one its words call for.
func GoalEmojiOrPicked(goalEmoji, goalTitle, goalDescription string) string {
	if strings.TrimSpace(goalEmoji) != "" {
		return goalEmoji
	}
	return PickGoalEmoji(goalTitle, goalDescription)
}
