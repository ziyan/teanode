// Package budget projects spending, income and savings from a person's financial records.
package budget

import (
	"sort"

	"github.com/ziyan/teanode/internal/finance/rates"
)

type Calculator struct {
	fetcher *rates.Fetcher
}

// New uses stored rates only when fetcher is nil.
func New(fetcher *rates.Fetcher) *Calculator {
	return &Calculator{fetcher: fetcher}
}

func sortedKeys[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
