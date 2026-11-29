package models_test

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/models"
)

// A goal's emoji is exactly one emoji, however it is built, and nothing else.
func TestValidateGoalEmoji(t *testing.T) {
	for _, accepted := range []string{"🎯", "❤️", "👍🏽", "🇯🇵", "👨‍👩‍👧", "1️⃣", "🧑‍💻"} {
		if err := models.ValidateGoalEmoji(accepted); err != nil {
			t.Errorf("%q was refused: %s", accepted, err)
		}
	}
	for _, refused := range []string{"", "ok", "🎯 ", "🎯🎯", "a🎯", "©", "❤️🙏", strings.Repeat("👨‍👩‍👧", 2)} {
		if err := models.ValidateGoalEmoji(refused); err == nil {
			t.Errorf("%q was accepted", refused)
		}
	}
}

// The emoji of a goal with none is chosen from its words, the title first,
// and a goal that says nothing known gets the default.
func TestPickGoalEmoji(t *testing.T) {
	for _, expected := range []struct {
		title, description, want string
	}{
		{"Plan the autumn trip", "", "✈️"},
		{"Tidy my inbox every morning", "", "📬"},
		{"Run a marathon in spring", "", "🏃"},
		{"Weekly grocery list", "", "🛒"},
		{"Water the plants", "Remember the kitchen window", "🎯"},
		// The title wins over the description.
		{"Plan the autumn trip", "Keep the budget under a limit", "✈️"},
		{"Practice the cello", "Keep the budget under a limit", "💰"},
		{"Practice the cello", "", "🎯"},
		// Case and punctuation do not matter.
		{"FLIGHT-deals!", "", "✈️"},
		// A short keyword matches a word with a plain ending, not one it only begins.
		{"Two trips to the coast", "", "✈️"},
		{"Weekend shopping", "", "🛒"},
		{"Pay off the card", "", "💰"},
		{"Renew the card", "", "📄"},
		{"Sort the category list", "", "🎯"},
		{"Get ready by noon", "", "🎯"},
		// A word that only contains a keyword does not match it.
		{"Scatter plot of the arrangement", "", "🎯"},
		{"", "", "🎯"},
	} {
		if got := models.PickGoalEmoji(expected.title, expected.description); got != expected.want {
			t.Errorf("%q / %q: got %q, want %q", expected.title, expected.description, got, expected.want)
		}
	}
}

// Every emoji the table can choose is a valid one, so a picked emoji is
// never refused when it is sent back.
func TestPickedGoalEmojiAreValid(t *testing.T) {
	for _, title := range []string{"mail", "invoice", "budget", "flight", "shop", "doctor", "run", "diet", "sleep", "home", "family", "pet", "read", "movie", "music", "event", "calendar", "work", "report", "news", "weather", "car", "paperwork", "fix", "photo", "gift", "research", "zzz"} {
		picked := models.PickGoalEmoji(title, "")
		if err := models.ValidateGoalEmoji(picked); err != nil {
			t.Errorf("%q picked %q: %s", title, picked, err)
		}
	}
}

// A goal that has an emoji shows it; one without shows what its words call for.
func TestGoalEmojiOrPicked(t *testing.T) {
	if got := models.GoalEmojiOrPicked("🌱", "Plan the trip", ""); got != "🌱" {
		t.Errorf("got %q", got)
	}
	if got := models.GoalEmojiOrPicked("", "Plan the trip", ""); got != "✈️" {
		t.Errorf("got %q", got)
	}
}
