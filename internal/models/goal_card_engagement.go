package models

import (
	"fmt"
	"time"
)

// GoalCardEngagementRecentDays is how far back a goal's recent card
// engagement looks, so a goal can see a change in how its cards land.
const GoalCardEngagementRecentDays = 30

// GoalCardReaction is what the person did with one card a goal posted, as
// the database knows it. IsDiscussed says a message of theirs pointed the
// agent at the card, which is what pressing Discuss on it leads to.
type GoalCardReaction struct {
	FeedItemID string
	PostedAt   time.Time

	IsLiked     bool
	IsDiscussed bool
	IsActedOn   bool
	IsDismissed bool
	IsRead      bool

	// IsAnswerExpected is a card with buttons that nobody has pressed.
	IsAnswerExpected bool
}

// GoalCardEngagement counts how the person responded to the cards a goal
// posted. The buckets overlap (a liked card may also be dismissed), except
// that UsefulCardCount counts each card once, and ReadOnlyCardCount is the
// cards that were read and nothing else was done with.
type GoalCardEngagement struct {
	PostedCardCount    int `json:"postedCardCount"`
	UsefulCardCount    int `json:"usefulCardCount"`
	LikedCardCount     int `json:"likedCardCount"`
	DiscussedCardCount int `json:"discussedCardCount"`
	ActedOnCardCount   int `json:"actedOnCardCount"`
	ExpectedCardCount  int `json:"expectedCardCount"`
	DismissedCardCount int `json:"dismissedCardCount"`
	ReadOnlyCardCount  int `json:"readOnlyCardCount"`
	NotReadCardCount   int `json:"notReadCardCount"`
}

// CountGoalCardEngagement counts the reactions to the cards of a goal.
func CountGoalCardEngagement(reactions []*GoalCardReaction) *GoalCardEngagement {
	engagement := &GoalCardEngagement{}
	for _, reaction := range reactions {
		engagement.PostedCardCount++
		isUseful := reaction.IsLiked || reaction.IsDiscussed || reaction.IsActedOn
		if reaction.IsLiked {
			engagement.LikedCardCount++
		}
		if reaction.IsDiscussed {
			engagement.DiscussedCardCount++
		}
		if reaction.IsActedOn {
			engagement.ActedOnCardCount++
		}
		if isUseful {
			engagement.UsefulCardCount++
		}
		if reaction.IsDismissed {
			engagement.DismissedCardCount++
		}
		if reaction.IsAnswerExpected && !reaction.IsDismissed {
			engagement.ExpectedCardCount++
		}
		if !reaction.IsRead {
			engagement.NotReadCardCount++
		} else if !isUseful && !reaction.IsDismissed {
			engagement.ReadOnlyCardCount++
		}
	}
	return engagement
}

// RecentGoalCardReactions are the reactions to the cards posted on or after
// the moment.
func RecentGoalCardReactions(reactions []*GoalCardReaction, since time.Time) []*GoalCardReaction {
	recent := []*GoalCardReaction{}
	for _, reaction := range reactions {
		if !reaction.PostedAt.Before(since) {
			recent = append(recent, reaction)
		}
	}
	return recent
}

// Words says how the cards landed in the plain sentence a goal's own turn
// is given, empty for a goal that has posted none.
func (self *GoalCardEngagement) Words() string {
	if self == nil || self.PostedCardCount == 0 {
		return ""
	}
	return fmt.Sprintf("Your cards so far: %d of %d were useful to the person (%d liked, %d discussed, %d acted on); %d dismissed, %d read and left. "+
		"Post less of what is dismissed or left; more of what is liked, discussed or acted on.",
		self.UsefulCardCount, self.PostedCardCount, self.LikedCardCount, self.DiscussedCardCount, self.ActedOnCardCount,
		self.DismissedCardCount, self.ReadOnlyCardCount)
}
