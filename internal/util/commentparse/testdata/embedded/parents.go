package embedded

import "github.com/ziyan/teanode/internal/util/commentparse/testdata/embedded/child"

type Alias = child.Reader

type Direct interface {
	child.Reader
}

type Indirect interface {
	Alias
}

type Outer interface {
	Indirect
}
