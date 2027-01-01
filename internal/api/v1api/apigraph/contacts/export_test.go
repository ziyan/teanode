package contacts

func (self *ContactsResolver) TestContactsResolver() *ContactsResolver { return self }

var SharesReachingFor = (*ContactsResolver).sharesReachingFor
var CanListShareKind = (*ContactsResolver).canListShareKind
