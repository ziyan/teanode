package child

type Reader interface {
	// Read returns the next item.
	Read() string
}
