package passwords

func (self *PasswordsResolver) TestPasswordsResolver() *PasswordsResolver { return self }

var TakePasswordsListing = (*PasswordsResolver).takePasswordsListing
var PasswordWritesBurst = &passwordWritesBurst
var PasswordsListWriteTimeout = &passwordsListWriteTimeout
var PasswordsMutationNames = passwordsMutationNames
var IsSealedKeyForKeyPairText = isSealedKeyForKeyPairText

const PasswordsBusySentence = passwordsBusySentence
const PasswordsMutationsPerDocumentMost = passwordsMutationsPerDocumentMost
const PasswordsSealedKeyMostBytes = passwordsSealedKeyMostBytes
const PasswordUnlockFailuresBurst = passwordUnlockFailuresBurst

var LimitPasswordsListWrite = limitPasswordsListWrite
