// Package recordings resolves recordings, playback, transcripts and sharing.
package recordings

import (
	"context"
	"net/http"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

// RecordingResolver exposes only API operations as methods.
type RecordingResolver struct {
	Database            db.Database
	Config              config.Store
	Storage             storage.Storage
	AgentWorker         func() *agent.Agent
	RequireAccount      func(context.Context) (*models.User, error)
	AuditPrincipal      func(*http.Request, *models.User, *models.User) db.AuditPrincipal
	ImpersonatorOf      func(*http.Request, *models.User) (*models.User, error)
	TellAboutShare      func(context.Context, *models.User, models.ShareReceivedNote, string, string) error
	AgentOfPerson       func(string) (*models.Agent, error)
	UsernameOfToken     func(*http.Request, string) string
	WriteJSON           func(http.ResponseWriter, int, any)
	ReadableAsJSON      func(*http.Request) error
	HelloWait           time.Duration
	VoiceSessionLongest time.Duration
	VoiceSilenceLongest time.Duration
	VoiceBudgetRecheck  time.Duration
}

func RecordingLiveView(resolver *RecordingResolver) http.HandlerFunc {
	return resolver.recordingLiveView
}

func RecordingPlaybackView(resolver *RecordingResolver) http.HandlerFunc {
	return resolver.recordingPlaybackView
}

func RecordingPartView(resolver *RecordingResolver) http.HandlerFunc {
	return resolver.recordingPartView
}

func RecordingMediaView(resolver *RecordingResolver) http.HandlerFunc {
	return resolver.recordingMediaView
}

func RecordingCompleteView(resolver *RecordingResolver) http.HandlerFunc {
	return resolver.recordingCompleteView
}
