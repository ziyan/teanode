package apigraph

import (
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/place"
)

func testPlaceProviderFor(configuration *config.Configuration) (place.Provider, error) {
	return place.NewProviderForTests(configuration.Places, place.UserAgent(configuration))
}
