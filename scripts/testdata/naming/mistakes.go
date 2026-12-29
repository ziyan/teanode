// Package naming has one mistake for each rule of .gogolint.yaml. `make
// check-naming` fails when the checker does not report every one: a checker
// built with an older Go than go.mod names reports nothing and succeeds.
package naming

import (
	"errors"
	"sync"
)

type mistakes struct {
	lock   sync.Mutex
	userID string `jsno:"userId"`
}

func (m *mistakes) set(userId string) {
	m.lock.Lock()
	m.userID = userId
	m.lock.Unlock()
}

func start(cmd string) error {
	go func() {
		x := cmd
		println(x)
	}()
	return errors.New("no prefix")
}
