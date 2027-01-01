package graphtest

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ziyan/teanode/internal/db"
)

type QueryTransactionDatabase struct {
	db.Database
	ActiveCount          atomic.Int64
	BeginCount           atomic.Int64
	HasNestedTransaction atomic.Bool
	mutex                sync.Mutex
	depthByGoroutine     map[uint64]int
	idle                 chan struct{}
}

func (self *QueryTransactionDatabase) Transaction(function func(db.Transaction) error) error {
	return self.TransactionContext(context.Background(), function)
}

func (self *QueryTransactionDatabase) TransactionContext(ctx context.Context, function func(db.Transaction) error) error {
	self.BeginCount.Add(1)
	return self.Database.TransactionContext(ctx, func(transaction db.Transaction) error {
		var stack [64]byte
		fields := strings.Fields(string(stack[:runtime.Stack(stack[:], false)]))
		goroutineId, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			panic(err)
		}
		self.transactionStarted(goroutineId)
		defer self.transactionFinished(goroutineId)
		return function(transaction)
	})
}

func (self *QueryTransactionDatabase) transactionStarted(goroutineId uint64) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.depthByGoroutine == nil {
		self.depthByGoroutine = make(map[uint64]int)
	}
	if self.depthByGoroutine[goroutineId] > 0 {
		self.HasNestedTransaction.Store(true)
	}
	self.depthByGoroutine[goroutineId]++
	if self.ActiveCount.Add(1) == 1 {
		self.idle = make(chan struct{})
	}
}

func (self *QueryTransactionDatabase) transactionFinished(goroutineId uint64) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.depthByGoroutine[goroutineId]--
	if self.depthByGoroutine[goroutineId] == 0 {
		delete(self.depthByGoroutine, goroutineId)
	}
	if self.ActiveCount.Add(-1) == 0 {
		close(self.idle)
		self.idle = nil
	}
}

func (self *QueryTransactionDatabase) idleChannel() chan struct{} {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.idle
}

func (self *QueryTransactionDatabase) WaitForIdle(ctx context.Context) error {
	deadline, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for {
		idle := self.idleChannel()
		if idle == nil {
			return nil
		}
		select {
		case <-idle:
		case <-deadline.Done():
			return deadline.Err()
		}
	}
}
