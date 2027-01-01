package contracts

// Attachment describes a file attached to a message. The content is not
// included; it is fetched separately.
type Attachment struct {
	// Index in the message, which is how it is fetched: the message is
	// stored and never changes, so its parts keep their order.
	Index int `json:"index"`

	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`

	// Inline attachments are referenced from the HTML rather than listed.
	Inline bool `json:"inline"`
}
