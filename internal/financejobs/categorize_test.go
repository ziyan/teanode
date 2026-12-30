package financejobs

import (
	"testing"

	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/models"
)

// The categorize model is offered the other category, marked as what fits
// none of the others whatever the person named it, so a transaction it
// can read but not place has somewhere to go. Hidden, it is not offered,
// like any hidden spending category.
func TestCategorizeModelIsOfferedTheOtherCategory(t *testing.T) {
	t.Parallel()
	choices := spendingCategoryChoices([]*models.SpendingCategory{
		{ID: "groceries", SpendingCategoryName: finance.SpendingCategoryGroceries},
		{ID: "other", SpendingCategoryName: "odds and ends", IsOther: true},
		{ID: "own-other", SpendingCategoryName: finance.SpendingCategoryOther},
	})
	if choices["other"] != "odds and ends"+otherChoiceSuffix || choices["own-other"] != finance.SpendingCategoryOther || len(choices) != 3 {
		t.Errorf("the choices: %v", choices)
	}
	hidden := spendingCategoryChoices([]*models.SpendingCategory{
		{ID: "groceries", SpendingCategoryName: finance.SpendingCategoryGroceries},
		{ID: "other", SpendingCategoryName: finance.SpendingCategoryOther, IsOther: true, IsHidden: true},
	})
	if _, isOffered := hidden["other"]; isOffered {
		t.Errorf("a hidden other category is not offered: %v", hidden)
	}
}

// The categorize model is never offered the transfer category: what it
// cannot place is spending until something surer says otherwise.
func TestCategorizeModelIsNotOfferedTheTransferCategory(t *testing.T) {
	t.Parallel()
	choices := spendingCategoryChoices([]*models.SpendingCategory{
		{ID: "groceries", SpendingCategoryName: finance.SpendingCategoryGroceries},
		{ID: "income", SpendingCategoryName: finance.SpendingCategoryIncome, IsIncome: true},
		{ID: "transfer", SpendingCategoryName: finance.SpendingCategoryTransfer, IsTransfer: true},
	})
	if _, isOffered := choices["transfer"]; isOffered || len(choices) != 2 || choices["income"] != "income (income)" {
		t.Errorf("the choices: %v", choices)
	}
}
