package models

import (
	"strings"
	"testing"
	"time"
)

// Every bucket is counted, and a card that is liked, discussed and acted on
// is one useful card, not three.
func TestCountGoalCardEngagementCountsEachCardOnceAsUseful(t *testing.T) {
	reactions := []*GoalCardReaction{
		{IsRead: true, IsLiked: true},
		{IsRead: true, IsLiked: true, IsDiscussed: true, IsActedOn: true},
		{IsRead: true, IsDiscussed: true},
		{IsRead: true, IsActedOn: true},
		{IsRead: true, IsDismissed: true},
		{IsRead: true, IsLiked: true, IsDismissed: true},
		{IsRead: true},
		{IsRead: true},
		{IsRead: false, IsAnswerExpected: true},
		{IsRead: true, IsAnswerExpected: true, IsDismissed: true},
		{},
	}
	got := CountGoalCardEngagement(reactions)
	want := GoalCardEngagement{
		PostedCardCount: 11, UsefulCardCount: 5, LikedCardCount: 3, DiscussedCardCount: 2, ActedOnCardCount: 2,
		ExpectedCardCount: 1, DismissedCardCount: 3, ReadOnlyCardCount: 2, NotReadCardCount: 2,
	}
	if *got != want {
		t.Fatalf("got %+v, want %+v", *got, want)
	}
}

func TestRecentGoalCardReactionsKeepsTheLastDays(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	reactions := []*GoalCardReaction{
		{FeedItemID: "old", PostedAt: now.AddDate(0, 0, -31)},
		{FeedItemID: "edge", PostedAt: now.AddDate(0, 0, -GoalCardEngagementRecentDays)},
		{FeedItemID: "new", PostedAt: now.AddDate(0, 0, -1)},
	}
	recent := RecentGoalCardReactions(reactions, now.AddDate(0, 0, -GoalCardEngagementRecentDays))
	if len(recent) != 2 || recent[0].FeedItemID != "edge" || recent[1].FeedItemID != "new" {
		t.Fatalf("recent: %+v", recent)
	}
}

func TestGoalCardEngagementWords(t *testing.T) {
	if got := (&GoalCardEngagement{}).Words(); got != "" {
		t.Fatalf("a goal with no cards says nothing: %q", got)
	}
	var none *GoalCardEngagement
	if none.Words() != "" {
		t.Fatal("no engagement says nothing")
	}
	got := (&GoalCardEngagement{PostedCardCount: 85, UsefulCardCount: 4, LikedCardCount: 3, DiscussedCardCount: 1, DismissedCardCount: 51, ReadOnlyCardCount: 34}).Words()
	if !strings.HasPrefix(got, "Your cards so far: 4 of 85 were useful to the person (3 liked, 1 discussed, 0 acted on); 51 dismissed, 34 read and left.") {
		t.Fatalf("words: %q", got)
	}
}
