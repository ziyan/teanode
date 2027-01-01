package chat

func (self *ChatResolver) TestChatResolver() *ChatResolver { return self }

func SetTestChatLimits(resolver *ChatResolver) {
	resolver.chatLimitsOnce.Do(func() { resolver.chatLimitsValue = newChatRateLimits(1.0 / (24 * 60 * 60)) })
}

var TestRecipientsOf = recipientsOf
