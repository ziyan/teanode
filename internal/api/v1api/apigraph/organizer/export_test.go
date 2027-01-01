package organizer

import "github.com/ziyan/teanode/internal/db"

func (self *OrganizerResolver) TestOrganizerResolver() *OrganizerResolver { return self }

func SubscribeForTest(resolver *OrganizerResolver) func(db.Database, string) (<-chan db.ShoppingEvent, func(), error) {
	return resolver.shoppingEvents.subscribe
}
