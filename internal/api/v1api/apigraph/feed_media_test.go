package apigraph

import (
	feedapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/feed"
	"github.com/ziyan/teanode/internal/models"
)

func feedMediaViews(item *models.AgentFeedItem) []*AgentFeedMediaView {
	return feedapi.FeedMediaViews(item)
}
