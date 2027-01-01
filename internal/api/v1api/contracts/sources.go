package contracts

// AgentCollection is one calendar or address book as a source.
type AgentCollection struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	// Kind is "calendar" or "addressBook".
	Kind string `json:"kind"`

	// CalendarKind is, for a calendar, what it holds: events, or reminders.
	// The reminders list is a calendar too, so a client that means the
	// person's diary asks for the events one. Null on an address book.
	CalendarKind string `json:"calendarKind,omitempty" graphapi:"nullable"`

	// Granted says the agent may read it.
	Granted bool `json:"granted"`

	// Items is how many things are in it: events in the next month for a
	// calendar, people for an address book. What makes the switch a
	// decision rather than a guess.
	Items int `json:"items"`
}

// GrantAgentSourceArguments name a collection and say whether the agent may
// read it.
type GrantAgentSourceArguments struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Granted bool   `json:"granted"`
}
