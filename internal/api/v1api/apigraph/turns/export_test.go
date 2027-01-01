package turns

import "github.com/ziyan/teanode/internal/web"

func (self *TurnsResolver) TestTurnsResolver() *TurnsResolver { return self }

func ResolverOf(component web.Component) *TurnsResolver {
	return component.(interface{ TestTurnsResolver() *TurnsResolver }).TestTurnsResolver()
}
