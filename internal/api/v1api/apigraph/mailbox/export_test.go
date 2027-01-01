package mailbox

func (self *MailboxResolver) TestMailboxResolver() *MailboxResolver { return self }

var SaveDraft = (*MailboxResolver).saveDraft
var RemoveDraft = (*MailboxResolver).removeDraft
var PostOneClick = postOneClick
var UnsubscribeSubject = unsubscribeSubject
