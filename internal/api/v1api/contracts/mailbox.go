package contracts

import "github.com/ziyan/teanode/internal/models"

type CreateMailboxAppPasswordArguments struct {
	MailboxID string `json:"mailboxId"`

	// What the device is called: "Phone", "Laptop Thunderbird"
	Name string `json:"name"`
}

// CreatedAppPassword is an app password at the one moment its secret is known.
type CreatedAppPassword struct {
	AppPassword *models.MailboxAppPassword `json:"appPassword"`

	// The password to type into the mail program. Not stored; only its hash is.
	Password string `json:"password"`

	// The login name to go with it: one of the mailbox's addresses.
	Username string `json:"username"`
}

type MailProgramSettings struct {
	// Host for IMAP, which is the server's mail host
	IMAPHost string `json:"imapHost"`

	// Port with STARTTLS; zero when the listener is off
	IMAPPort int `json:"imapPort"`

	// Port with TLS from the first byte; zero when the listener is off
	IMAPSPort int `json:"imapsPort"`

	// Host and port for sending, with STARTTLS
	SubmissionHost string `json:"submissionHost"`
	SubmissionPort int    `json:"submissionPort"`

	// DAVHost is what a phone is given to find the address book and the
	// calendar: the name, and the port when it is not the usual one. A
	// client is pointed at the host and finds the rest itself, through the
	// .well-known addresses, which is the whole reason those exist.
	//
	// Empty when nothing here is reachable under a name of its own, in
	// which case a person is better told nothing than told a guess.
	DAVHost string `json:"davHost,omitempty"`
}
