package sources

import (
	"context"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/sources"
)

func SourcesFitType(ctx context.Context, database db.Database, parsed *sources.Type) error {
	resolver := &SourcesResolver{Database: database}
	return resolver.sourcesFitType(ctx, parsed)
}
