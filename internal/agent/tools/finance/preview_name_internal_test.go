package finance

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/client"
)

type unusedCategoryExecutor struct{}

func (unusedCategoryExecutor) Execute(context.Context, string, map[string]any, any) error { return nil }

func TestSpendingCategoryNameSelectsExactAndRefusesAmbiguity(test *testing.T) {
	first := &client.SpendingCategory{ID: "fixture-first", SpendingCategoryName: "Atlas"}
	second := &client.SpendingCategory{ID: "fixture-second", SpendingCategoryName: "atlas"}
	lookup := &previewLookup{
		executor:           unusedCategoryExecutor{},
		spendingCategories: []*client.SpendingCategory{first, second},
		isRead:             map[string]bool{"SpendingCategories": true},
	}
	for _, selection := range []struct {
		name string
		want *client.SpendingCategory
	}{{"Atlas", first}, {"atlas", second}, {"ATLAS", nil}} {
		if chosen := lookup.spendingCategoryFor(selection.name); chosen != selection.want {
			test.Errorf("%q selected %v; want %v", selection.name, chosen, selection.want)
		}
	}
}
