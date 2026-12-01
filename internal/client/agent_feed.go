package client

import (
	"context"
	"time"
)

// The feed: what the agent says without being asked, as cards, newest first.

// AgentFeedFactRow is one line of a card's short table.
type AgentFeedFactRow struct {
	FactLabel string `json:"factLabel"`
	FactValue string `json:"factValue"`
}

// AgentFeedSourceLink is a page a card is built from.
type AgentFeedSourceLink struct {
	SourceTitle string `json:"sourceTitle"`
	SourceURL   string `json:"sourceUrl"`
}

// AgentFeedChoice is a button of a card; ChoiceRole is action, dismiss,
// discuss or open.
type AgentFeedChoice struct {
	ChoiceKey   string `json:"choiceKey"`
	ChoiceLabel string `json:"choiceLabel"`
	ChoiceRole  string `json:"choiceRole"`
}

// AgentFeedReference is a record a card points at.
type AgentFeedReference struct {
	ItemID               string `json:"itemId,omitempty"`
	ThreadID             string `json:"threadId,omitempty"`
	Subject              string `json:"subject,omitempty"`
	From                 string `json:"from,omitempty"`
	Path                 string `json:"path,omitempty"`
	Name                 string `json:"name,omitempty"`
	FinanceTransactionID string `json:"financeTransactionId,omitempty"`
	RecordingID          string `json:"recordingId,omitempty"`
	RecordingTitle       string `json:"recordingTitle,omitempty"`
	PhotoID              string `json:"photoId,omitempty"`
	PhotoTitle           string `json:"photoTitle,omitempty"`
}

// AgentFeedChartSeries is one line of a series chart; a nil value is none.
type AgentFeedChartSeries struct {
	SeriesName string     `json:"seriesName"`
	SeriesRole string     `json:"seriesRole"`
	Values     []*float64 `json:"values"`
}

// AgentFeedChartMarker is a labeled vertical rule at one of the axis labels.
type AgentFeedChartMarker struct {
	MarkerAt    string `json:"markerAt"`
	MarkerLabel string `json:"markerLabel"`
}

// AgentFeedChartBar is one bar of a bar chart.
type AgentFeedChartBar struct {
	BarLabel string  `json:"barLabel"`
	BarValue float64 `json:"barValue"`
}

// AgentFeedChartBlock is a chart on a card, a series over time or bars,
// with the line saying where and when its numbers were read.
type AgentFeedChartBlock struct {
	ChartKind  string                 `json:"chartKind"`
	ChartTitle string                 `json:"chartTitle"`
	Unit       string                 `json:"unit"`
	Provenance string                 `json:"provenance"`
	XLabels    []string               `json:"xLabels"`
	Series     []AgentFeedChartSeries `json:"series"`
	Markers    []AgentFeedChartMarker `json:"markers"`
	Bars       []AgentFeedChartBar    `json:"bars"`
}

// AgentFeedItem is one card.
type AgentFeedItem struct {
	FeedItemID        string                `json:"feedItemId"`
	FeedItemKind      string                `json:"feedItemKind"`
	FeedSourceKind    string                `json:"feedSourceKind"`
	FeedSourceID      string                `json:"feedSourceId"`
	FeedSourceTitle   string                `json:"feedSourceTitle"`
	RunConversationID string                `json:"runConversationId"`
	Title             string                `json:"title"`
	Body              string                `json:"body"`
	PictureSymbol     string                `json:"pictureSymbol"`
	FactRows          []AgentFeedFactRow    `json:"factRows"`
	SourceLinks       []AgentFeedSourceLink `json:"sourceLinks"`
	RecordReferences  []AgentFeedReference  `json:"recordReferences"`
	ChartBlocks       []AgentFeedChartBlock `json:"chartBlocks"`
	Choices           []AgentFeedChoice     `json:"choices"`
	IsResolved        bool                  `json:"isResolved"`
	ResolvedAt        *time.Time            `json:"resolvedAt"`
	ResolutionNote    string                `json:"resolutionNote"`
	ResolvedByKind    string                `json:"resolvedByKind"`
	PostNotes         []string              `json:"postNotes"`
	ChosenChoiceKey   string                `json:"chosenChoiceKey"`
	ChosenAt          *time.Time            `json:"chosenAt"`
	OutcomeText       string                `json:"outcomeText"`
	IsOutcomePending  bool                  `json:"isOutcomePending"`
	FeedUrgency       string                `json:"feedUrgency"`
	IsLiked           bool                  `json:"isLiked"`
	IsRead            bool                  `json:"isRead"`
	IsDismissed       bool                  `json:"isDismissed"`
	DismissedAt       *time.Time            `json:"dismissedAt"`
	FeedStackKey      string                `json:"feedStackKey"`
	StackItemCount    int                   `json:"stackItemCount"`
	StackUnreadCount  int                   `json:"stackUnreadCount"`
	FeedStackTitle    string                `json:"feedStackTitle"`
	StackPosition     *int                  `json:"stackPosition"`
	FeedCardLayout    string                `json:"feedCardLayout"`
	LayoutContent     string                `json:"layoutContent"`
	FeedMedia         []AgentFeedMedia      `json:"feedMedia"`
	PostedAt          time.Time             `json:"postedAt"`
	UpdatedAt         time.Time             `json:"updatedAt"`
}

// AgentFeedMedia is a picture or video on a card.
type AgentFeedMedia struct {
	MediaKey      string `json:"mediaKey"`
	FeedMediaKind string `json:"feedMediaKind"`
	ImageURL      string `json:"imageUrl"`
	VideoURL      string `json:"videoUrl"`
	LinkURL       string `json:"linkUrl"`
	SiteName      string `json:"siteName"`
	MediaCaption  string `json:"mediaCaption"`
	WidthPixels   *int   `json:"widthPixels"`
	HeightPixels  *int   `json:"heightPixels"`
	ListRowIndex  *int   `json:"listRowIndex"`
	CameraName    string `json:"cameraName"`
	CapturedAt    string `json:"capturedAt"`
	StillReason   string `json:"stillReason"`
	PlaybackURL   string `json:"playbackUrl"`
	LiveURL       string `json:"liveUrl"`

	FileAttachmentID string `json:"fileAttachmentId"`
	FileName         string `json:"fileName"`
	FileContentType  string `json:"fileContentType"`
	FileSize         *int64 `json:"fileSize"`
	FileURL          string `json:"fileUrl"`
}

// AgentFeedPage is a page of the feed.
type AgentFeedPage struct {
	FeedItems   []*AgentFeedItem `json:"feedItems"`
	NextCursor  string           `json:"nextCursor"`
	UnreadCount int              `json:"unreadCount"`
}

const (
	feedItemFields = `feedItemId feedItemKind feedSourceKind feedSourceId feedSourceTitle runConversationId title body pictureSymbol
		factRows { factLabel factValue } sourceLinks { sourceTitle sourceUrl }
		recordReferences { itemId threadId subject from path name financeTransactionId recordingId recordingTitle photoId photoTitle }
		chartBlocks { chartKind chartTitle unit provenance xLabels series { seriesName seriesRole values } markers { markerAt markerLabel } bars { barLabel barValue } }
		choices { choiceKey choiceLabel choiceRole } isResolved resolvedAt resolutionNote resolvedByKind postNotes chosenChoiceKey chosenAt outcomeText isOutcomePending
		feedUrgency isLiked isRead isDismissed dismissedAt feedStackKey stackItemCount stackUnreadCount feedStackTitle stackPosition feedCardLayout layoutContent postedAt updatedAt
		feedMedia { mediaKey feedMediaKind imageUrl videoUrl linkUrl siteName mediaCaption widthPixels heightPixels listRowIndex cameraName capturedAt stillReason playbackUrl liveUrl fileAttachmentId fileName fileContentType fileSize fileUrl }`

	// DocumentPostAgentFeedItem is also what the feed tool sends.
	postFields = `$feedItemId: String, $feedItemKind: String, $feedSourceKind: String, $feedSourceId: String, $runConversationId: String,
		$title: String, $body: String, $pictureSymbol: String, $factRows: [FeedFactRowInput!], $sourceLinks: [FeedSourceLinkInput!],
		$coalesceKey: String, $feedUrgency: String, $stackKey: String, $stackPosition: Int, $stackTitle: String, $cardLayout: String, $layoutContent: String, $choices: [FeedChoiceInput!], $chartBlocks: [FeedChartBlockInput!], $media: [AgentFeedMediaInput!]`
	postArguments = `feedItemId: $feedItemId, feedItemKind: $feedItemKind, feedSourceKind: $feedSourceKind, feedSourceId: $feedSourceId,
			runConversationId: $runConversationId, title: $title, body: $body, pictureSymbol: $pictureSymbol, factRows: $factRows,
			sourceLinks: $sourceLinks, coalesceKey: $coalesceKey, feedUrgency: $feedUrgency, stackKey: $stackKey, stackPosition: $stackPosition, stackTitle: $stackTitle, cardLayout: $cardLayout, layoutContent: $layoutContent, choices: $choices, chartBlocks: $chartBlocks, media: $media`
)

// The documents the command line and the feed tool send, exported so a test
// can check them against the schema.
const (
	DocumentListAgentFeed = `query ($first: Int, $after: String, $includeDismissed: Boolean, $isDismissedOnly: Boolean, $isUnreadOnly: Boolean) {
		ListAgentFeed(first: $first, after: $after, includeDismissed: $includeDismissed, isDismissedOnly: $isDismissedOnly, isUnreadOnly: $isUnreadOnly) {
			feedItems { ` + feedItemFields + ` } nextCursor unreadCount
		}
	}`
	DocumentListAgentFeedStack = `query ($feedStackKey: String!, $first: Int, $after: String) {
		ListAgentFeedStack(feedStackKey: $feedStackKey, first: $first, after: $after) {
			feedItems { ` + feedItemFields + ` } nextCursor unreadCount
		}
	}`
	DocumentGetAgentFeedItem = `query ($feedItemId: String!) {
		GetAgentFeedItem(feedItemId: $feedItemId) { ` + feedItemFields + ` }
	}`
	DocumentChooseAgentFeedItem = `mutation ($feedItemId: String!, $choiceKey: String!, $runConversationId: String) {
		ChooseAgentFeedItem(feedItemId: $feedItemId, choiceKey: $choiceKey, runConversationId: $runConversationId) { ` + feedItemFields + ` }
	}`
	DocumentLikeAgentFeedItem = `mutation ($feedItemId: String!, $isLiked: Boolean!) {
		LikeAgentFeedItem(feedItemId: $feedItemId, isLiked: $isLiked) { ` + feedItemFields + ` }
	}`
	DocumentShowLessLikeAgentFeedItem = `mutation ($feedItemId: String!) {
		ShowLessLikeAgentFeedItem(feedItemId: $feedItemId) { ` + feedItemFields + ` }
	}`
	DocumentDismissAgentFeedItems = `mutation ($feedItemIds: [String!], $feedStackKey: String, $isEveryReadCard: Boolean) {
		DismissAgentFeedItems(feedItemIds: $feedItemIds, feedStackKey: $feedStackKey, isEveryReadCard: $isEveryReadCard)
	}`
	DocumentRestoreAgentFeedItems = `mutation ($feedItemIds: [String!]!) {
		RestoreAgentFeedItems(feedItemIds: $feedItemIds)
	}`
	DocumentWithdrawAgentFeedItem = `mutation ($feedItemId: String!) {
		WithdrawAgentFeedItem(feedItemId: $feedItemId)
	}`
	DocumentResolveAgentFeedItem = `mutation ($feedItemId: String!, $resolutionNote: String, $runConversationId: String) {
		ResolveAgentFeedItem(feedItemId: $feedItemId, resolutionNote: $resolutionNote, runConversationId: $runConversationId) { ` + feedItemFields + ` }
	}`
	DocumentUnresolveAgentFeedItem = `mutation ($feedItemId: String!, $runConversationId: String) {
		UnresolveAgentFeedItem(feedItemId: $feedItemId, runConversationId: $runConversationId) { ` + feedItemFields + ` }
	}`
	DocumentMarkAgentFeedRead = `mutation ($feedItemIds: [String!]!) {
		MarkAgentFeedRead(feedItemIds: $feedItemIds)
	}`
	DocumentDiscussAgentFeedItem = `mutation ($feedItemId: String!) {
		DiscussAgentFeedItem(feedItemId: $feedItemId)
	}`
	DocumentPostAgentFeedItem = `mutation (` + postFields + `) {
		PostAgentFeedItem(` + postArguments + `) { ` + feedItemFields + ` }
	}`
)

// ListAgentFeed is a page of the feed, newest first, or with isDismissedOnly
// a page of the dismissed cards, the most recently dismissed first, or with
// isUnreadOnly only the cards not yet read.
func ListAgentFeed(ctx context.Context, connection *Client, first int, after string, includeDismissed, isDismissedOnly, isUnreadOnly bool) (*AgentFeedPage, error) {
	var result struct {
		ListAgentFeed *AgentFeedPage `json:"ListAgentFeed"`
	}
	variables := map[string]any{"includeDismissed": includeDismissed}
	if isDismissedOnly {
		variables["isDismissedOnly"] = true
	}
	if isUnreadOnly {
		variables["isUnreadOnly"] = true
	}
	if first > 0 {
		variables["first"] = first
	}
	if after != "" {
		variables["after"] = after
	}
	if err := connection.Execute(ctx, DocumentListAgentFeed, variables, &result); err != nil {
		return nil, err
	}
	return result.ListAgentFeed, nil
}

// ListAgentFeedStack is the cards of one stack, newest first.
func ListAgentFeedStack(ctx context.Context, connection *Client, feedStackKey string, first int, after string) (*AgentFeedPage, error) {
	var result struct {
		ListAgentFeedStack *AgentFeedPage `json:"ListAgentFeedStack"`
	}
	variables := map[string]any{"feedStackKey": feedStackKey}
	if first > 0 {
		variables["first"] = first
	}
	if after != "" {
		variables["after"] = after
	}
	if err := connection.Execute(ctx, DocumentListAgentFeedStack, variables, &result); err != nil {
		return nil, err
	}
	return result.ListAgentFeedStack, nil
}

// GetAgentFeedItem is one card.
func GetAgentFeedItem(ctx context.Context, connection *Client, feedItemId string) (*AgentFeedItem, error) {
	var result struct {
		GetAgentFeedItem *AgentFeedItem `json:"GetAgentFeedItem"`
	}
	if err := connection.Execute(ctx, DocumentGetAgentFeedItem, map[string]any{"feedItemId": feedItemId}, &result); err != nil {
		return nil, err
	}
	return result.GetAgentFeedItem, nil
}

// ChooseAgentFeedItem presses a button of a card.
func ChooseAgentFeedItem(ctx context.Context, connection *Client, feedItemId, choiceKey string) (*AgentFeedItem, error) {
	var result struct {
		ChooseAgentFeedItem *AgentFeedItem `json:"ChooseAgentFeedItem"`
	}
	if err := connection.Execute(ctx, DocumentChooseAgentFeedItem, map[string]any{"feedItemId": feedItemId, "choiceKey": choiceKey}, &result); err != nil {
		return nil, err
	}
	return result.ChooseAgentFeedItem, nil
}

// LikeAgentFeedItem likes a card or takes the like back.
func LikeAgentFeedItem(ctx context.Context, connection *Client, feedItemId string, isLiked bool) (*AgentFeedItem, error) {
	var result struct {
		LikeAgentFeedItem *AgentFeedItem `json:"LikeAgentFeedItem"`
	}
	if err := connection.Execute(ctx, DocumentLikeAgentFeedItem, map[string]any{"feedItemId": feedItemId, "isLiked": isLiked}, &result); err != nil {
		return nil, err
	}
	return result.LikeAgentFeedItem, nil
}

// ShowLessLikeAgentFeedItem asks for fewer cards like this one and dismisses it.
func ShowLessLikeAgentFeedItem(ctx context.Context, connection *Client, feedItemId string) (*AgentFeedItem, error) {
	var result struct {
		ShowLessLikeAgentFeedItem *AgentFeedItem `json:"ShowLessLikeAgentFeedItem"`
	}
	if err := connection.Execute(ctx, DocumentShowLessLikeAgentFeedItem, map[string]any{"feedItemId": feedItemId}, &result); err != nil {
		return nil, err
	}
	return result.ShowLessLikeAgentFeedItem, nil
}

// DismissAgentFeedItems closes cards, named by id, by stack or all the read
// ones (give exactly one), and answers the ids it closed.
func DismissAgentFeedItems(ctx context.Context, connection *Client, feedItemIds []string, feedStackKey string, isEveryReadCard bool) ([]string, error) {
	var result struct {
		DismissAgentFeedItems []string `json:"DismissAgentFeedItems"`
	}
	variables := map[string]any{}
	if len(feedItemIds) > 0 {
		variables["feedItemIds"] = feedItemIds
	}
	if feedStackKey != "" {
		variables["feedStackKey"] = feedStackKey
	}
	if isEveryReadCard {
		variables["isEveryReadCard"] = true
	}
	if err := connection.Execute(ctx, DocumentDismissAgentFeedItems, variables, &result); err != nil {
		return nil, err
	}
	return result.DismissAgentFeedItems, nil
}

// RestoreAgentFeedItems brings dismissed cards back and answers the ids it
// restored.
func RestoreAgentFeedItems(ctx context.Context, connection *Client, feedItemIds []string) ([]string, error) {
	var result struct {
		RestoreAgentFeedItems []string `json:"RestoreAgentFeedItems"`
	}
	if err := connection.Execute(ctx, DocumentRestoreAgentFeedItems, map[string]any{"feedItemIds": feedItemIds}, &result); err != nil {
		return nil, err
	}
	return result.RestoreAgentFeedItems, nil
}

// ResolveAgentFeedItem marks a card resolved, with an optional one line
// saying what cleared.
func ResolveAgentFeedItem(ctx context.Context, connection *Client, feedItemId, resolutionNote string) (*AgentFeedItem, error) {
	var result struct {
		ResolveAgentFeedItem *AgentFeedItem `json:"ResolveAgentFeedItem"`
	}
	variables := map[string]any{"feedItemId": feedItemId}
	if resolutionNote != "" {
		variables["resolutionNote"] = resolutionNote
	}
	if err := connection.Execute(ctx, DocumentResolveAgentFeedItem, variables, &result); err != nil {
		return nil, err
	}
	return result.ResolveAgentFeedItem, nil
}

// UnresolveAgentFeedItem takes the resolved mark off a card.
func UnresolveAgentFeedItem(ctx context.Context, connection *Client, feedItemId string) (*AgentFeedItem, error) {
	var result struct {
		UnresolveAgentFeedItem *AgentFeedItem `json:"UnresolveAgentFeedItem"`
	}
	if err := connection.Execute(ctx, DocumentUnresolveAgentFeedItem, map[string]any{"feedItemId": feedItemId}, &result); err != nil {
		return nil, err
	}
	return result.UnresolveAgentFeedItem, nil
}

// MarkAgentFeedRead marks cards read and says how many were newly read.
func MarkAgentFeedRead(ctx context.Context, connection *Client, feedItemIds []string) (int, error) {
	var result struct {
		MarkAgentFeedRead int `json:"MarkAgentFeedRead"`
	}
	if err := connection.Execute(ctx, DocumentMarkAgentFeedRead, map[string]any{"feedItemIds": feedItemIds}, &result); err != nil {
		return 0, err
	}
	return result.MarkAgentFeedRead, nil
}

// DiscussAgentFeedItem is the main conversation's id, to talk about a card in.
func DiscussAgentFeedItem(ctx context.Context, connection *Client, feedItemId string) (string, error) {
	var result struct {
		DiscussAgentFeedItem string `json:"DiscussAgentFeedItem"`
	}
	if err := connection.Execute(ctx, DocumentDiscussAgentFeedItem, map[string]any{"feedItemId": feedItemId}, &result); err != nil {
		return "", err
	}
	return result.DiscussAgentFeedItem, nil
}

// PostAgentFeedItem posts a card; the variables are the mutation's.
func PostAgentFeedItem(ctx context.Context, connection *Client, variables map[string]any) (*AgentFeedItem, error) {
	var result struct {
		PostAgentFeedItem *AgentFeedItem `json:"PostAgentFeedItem"`
	}
	if err := connection.Execute(ctx, DocumentPostAgentFeedItem, variables, &result); err != nil {
		return nil, err
	}
	return result.PostAgentFeedItem, nil
}

// WithdrawAgentFeedItem takes a card back for good.
func WithdrawAgentFeedItem(ctx context.Context, connection *Client, feedItemId string) error {
	var result struct {
		WithdrawAgentFeedItem bool `json:"WithdrawAgentFeedItem"`
	}
	return connection.Execute(ctx, DocumentWithdrawAgentFeedItem, map[string]any{"feedItemId": feedItemId}, &result)
}
