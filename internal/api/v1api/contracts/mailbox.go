package contracts

type CreateMailboxAppPasswordArguments struct {
	MailboxID string `json:"mailboxId"`

	// What the device is called: "Phone", "Laptop Thunderbird"
	Name string `json:"name"`
}
