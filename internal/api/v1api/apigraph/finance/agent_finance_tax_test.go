package finance_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	financeapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/finance"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/models"
)

// inventedPaystubArguments is an invented paycheck that adds up: 4,000.00
// gross, 880.00 in taxes, 400.00 in deductions.
func inventedPaystubArguments(attachmentId, payDate string) financeapi.RecordPaystubArguments {
	return financeapi.RecordPaystubArguments{
		AgentAttachmentID: attachmentId, EmployerName: "Example Employer LLC", EmployeeName: "Pat Example", EmployeeTaxIDMask: "0123",
		PayDate: payDate, CurrencyCode: "USD", GrossAmount: "4000.00", YearToDateGrossAmount: "20000.00", NetAmount: "2720.00",
		PaystubLines: []financeapi.PaystubLine{
			{PaystubLineKind: "earning", Description: "Regular", CurrentAmount: "4000.00", YearToDateAmount: "20000.00"},
			{PaystubLineKind: "tax", Description: "Federal", PaystubTaxKind: "federal_income", CurrentAmount: "500.00", YearToDateAmount: "2500.00",
				CurrentWagesAmount: "3600.00", YearToDateWagesAmount: "18000.00"},
			{PaystubLineKind: "tax", Description: "State", PaystubTaxKind: "state_income", TaxJurisdictionCode: "CA", CurrentAmount: "380.00", YearToDateAmount: "1900.00"},
			{PaystubLineKind: "deduction", Description: "401(k)", PaystubDeductionKind: "retirement_traditional", CurrentAmount: "400.00", YearToDateAmount: "2000.00"},
		},
	}
}

// A paystub and a W-2 are recorded from the person's uploads, listed,
// read one by one, put together as a tax year and deleted; one that does
// not add up is refused until the person says to record it; another
// person reaches none of it, nor reads a file of the person's.
func TestPaystubsAndTaxFormsOnTheAPI(test *testing.T) {
	fixture := newFinanceFixture(test, true)
	resolver := fixture.resolver
	var stub, form *models.AgentAttachment
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		var err error
		if stub, err = tx.CreateAgentAttachment(&models.AgentAttachment{AgentID: fixture.ownerAgent.ID, Name: "stub.pdf", ContentType: "application/pdf", Size: 4, Text: "kept"}); err != nil {
			test.Fatalf("CreateAgentAttachment: %s", err)
		}
		if form, err = tx.CreateAgentAttachment(&models.AgentAttachment{AgentID: fixture.ownerAgent.ID, Name: "w2.pdf", ContentType: "application/pdf", Size: 4, IsTaxDocument: true}); err != nil {
			test.Fatalf("CreateAgentAttachment: %s", err)
		}
	})
	var paystubId, taxFormId string
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		unbalanced := inventedPaystubArguments(stub.ID, "2026-03-06")
		unbalanced.NetAmount = "2700.00"
		if _, err := resolver.RecordPaystub(ctx, unbalanced); !errors.Is(err, api.ErrInvalidArguments) || !strings.Contains(err.Error(), "20.00") {
			test.Fatalf("a paystub that does not add up is refused, naming the difference: %v", err)
		}
		isAccepted := true
		unbalanced.IsUnbalancedAccepted = &isAccepted
		accepted, err := resolver.RecordPaystub(ctx, unbalanced)
		if err != nil || accepted.PaystubCheckState != models.PaystubCheckStateUnbalanced {
			test.Fatalf("recorded as it is when the person says so: %+v %v", accepted, err)
		}
		recorded, err := resolver.RecordPaystub(ctx, inventedPaystubArguments(stub.ID, "2026-03-06"))
		if err != nil || recorded.ID != accepted.ID || recorded.PaystubCheckState != models.PaystubCheckStateBalanced {
			test.Fatalf("recording the same file again replaces it: %+v %v", recorded, err)
		}
		paystubId = recorded.ID
		marked, _ := tx.GetAgentAttachment(stub.ID)
		if marked.Text != "" || !marked.IsTaxDocument {
			test.Fatalf("the file is a tax document now, its text forgotten: %+v", marked)
		}
		view, err := resolver.RecordTaxForm(ctx, financeapi.RecordTaxFormArguments{
			AgentAttachmentID: form.ID, TaxYear: 2025, PayerName: "Example Employer LLC", RecipientName: "Pat Example",
			TaxFormEntries: []financeapi.TaxFormEntry{{BoxCode: "3", Amount: "10000.00"}, {BoxCode: "4", Amount: "620.00"}},
		})
		if err != nil || view.FinanceTaxForm.TaxFormKind != models.TaxFormKindW2 || len(view.TaxFormFindings) != 2 || !view.TaxFormFindings[0].IsAgreeing {
			test.Fatalf("the W-2 is recorded and agrees with itself: %+v %v", view, err)
		}
		taxFormId = view.FinanceTaxForm.ID
		if _, err := resolver.RecordTaxForm(ctx, financeapi.RecordTaxFormArguments{AgentAttachmentID: form.ID, TaxYear: 2025, PayerName: "Example", RecipientName: "Pat Example",
			RecipientTaxIDMask: "123-45-0123", TaxFormEntries: []financeapi.TaxFormEntry{{BoxCode: "1", Amount: "1.00"}}}); !errors.Is(err, api.ErrInvalidArguments) {
			test.Fatalf("more than four digits of a taxpayer number is refused: %v", err)
		}

		taxYear := 2026
		page, err := resolver.FinancePaystubs(ctx, financeapi.PaystubsArguments{TaxYear: &taxYear})
		if err != nil || page.TotalCount != 1 || page.FinancePaystubs[0].ID != paystubId || len(page.FinancePaystubs[0].PaystubLines) != 4 {
			test.Fatalf("the year's paystubs: %+v %v", page, err)
		}
		formYear := 2025
		forms, err := resolver.FinanceTaxForms(ctx, financeapi.TaxFormsArguments{TaxYear: &formYear})
		if err != nil || len(forms.TaxForms) != 1 || forms.TaxForms[0].FinanceTaxForm.ID != taxFormId {
			test.Fatalf("the year's W-2s: %+v %v", forms, err)
		}
		summary, err := resolver.TaxYear(ctx, financeapi.TaxYearArguments{TaxYear: 2026})
		if err != nil || len(summary.TaxYearEmployments) != 1 || summary.TaxYearEmployments[0].TaxYearFigureSource != finance.TaxYearFigureSourcePaystubs ||
			summary.Figures.WagesAmount != "18000.00" || summary.Figures.RetirementTraditionalAmount != "2000.00" {
			test.Fatalf("the year from the paystub's year to date: %+v %v", summary, err)
		}
		single := "single"
		if summary, err := resolver.TaxYear(ctx, financeapi.TaxYearArguments{TaxYear: 2026, TaxFilingStatus: &single}); err != nil || summary.TaxYearEstimate == nil ||
			summary.TaxYearEstimate.TaxFilingStatus != finance.TaxFilingStatusSingle {
			test.Fatalf("the year's tax is estimated for the filing status asked: %+v %v", summary, err)
		}
		if summary, _ := resolver.TaxYear(ctx, financeapi.TaxYearArguments{TaxYear: 2026}); !summary.TaxYearEstimate.IsTaxFilingStatusAssumed {
			test.Fatalf("with none kept, the filing status is assumed: %+v", summary.TaxYearEstimate)
		}
		if saved, err := resolver.SetTaxFilingStatus(ctx, financeapi.SetTaxFilingStatusArguments{TaxFilingStatus: "head_of_household"}); err != nil || saved != "head_of_household" {
			test.Fatalf("SetTaxFilingStatus: %q %v", saved, err)
		}
		if summary, _ := resolver.TaxYear(ctx, financeapi.TaxYearArguments{TaxYear: 2026}); summary.TaxYearEstimate.TaxFilingStatus != finance.TaxFilingStatusHeadOfHousehold ||
			summary.TaxYearEstimate.IsTaxFilingStatusAssumed {
			test.Fatalf("the kept filing status is the estimate's: %+v", summary.TaxYearEstimate)
		}
		if _, err := resolver.SetTaxFilingStatus(ctx, financeapi.SetTaxFilingStatusArguments{TaxFilingStatus: "jointly"}); !errors.Is(err, api.ErrInvalidArguments) {
			test.Fatalf("a filing status that is none of them is not kept: %v", err)
		}
		unknown := "jointly"
		if _, err := resolver.TaxYear(ctx, financeapi.TaxYearArguments{TaxYear: 2026, TaxFilingStatus: &unknown}); !errors.Is(err, api.ErrInvalidArguments) {
			test.Fatalf("a filing status that is none of them is refused: %v", err)
		}
		reading, err := resolver.ReadTaxDocument(ctx, financeapi.ReadTaxDocumentArguments{AgentAttachmentID: form.ID})
		if err != nil || len(reading.AgentJobIDs) != 1 || reading.AgentAttachmentIDs[0] != form.ID {
			test.Fatalf("reading a file queues one job: %+v %v", reading, err)
		}
		if _, err := resolver.ReadTaxDocument(ctx, financeapi.ReadTaxDocumentArguments{}); !errors.Is(err, api.ErrInvalidArguments) {
			test.Fatalf("reading needs a file or a message: %v", err)
		}
	})
	fixture.as(test, fixture.stranger, func(ctx context.Context, tx db.Transaction) {
		if _, err := resolver.FinancePaystub(ctx, financeapi.PaystubArguments{PaystubID: paystubId}); !errors.Is(err, api.ErrNotFound) {
			test.Fatalf("another person's paystub is not found: %v", err)
		}
		if _, err := resolver.ReadTaxDocument(ctx, financeapi.ReadTaxDocumentArguments{AgentAttachmentID: form.ID}); !errors.Is(err, api.ErrNotFound) {
			test.Fatalf("another person's file is not found: %v", err)
		}
		if _, err := resolver.RecordPaystub(ctx, inventedPaystubArguments(stub.ID, "2026-03-06")); !errors.Is(err, api.ErrNotFound) {
			test.Fatalf("another person's file cannot be recorded from: %v", err)
		}
	})
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		if isDeleted, err := resolver.DeletePaystub(ctx, financeapi.PaystubArguments{PaystubID: paystubId}); err != nil || !isDeleted {
			test.Fatalf("DeletePaystub: %v %v", isDeleted, err)
		}
		if isDeleted, err := resolver.DeleteTaxForm(ctx, financeapi.TaxFormArguments{TaxFormID: taxFormId}); err != nil || !isDeleted {
			test.Fatalf("DeleteTaxForm: %v %v", isDeleted, err)
		}
		if _, err := resolver.FinanceTaxForm(ctx, financeapi.TaxFormArguments{TaxFormID: taxFormId}); !errors.Is(err, api.ErrNotFound) {
			test.Fatalf("a deleted W-2 is not found: %v", err)
		}
	})
}

// The tax document address is the person's mailbox address with +taxes-
// and a token, the same each time it is asked, and another once
// regenerated.
func TestTaxDocumentAddressFromTheAPI(test *testing.T) {
	fixture, _, _ := newStatementFixture(test)
	var first, second, regenerated *financeapi.TaxDocumentAddressView
	for _, step := range []struct {
		view    **financeapi.TaxDocumentAddressView
		isRenew bool
	}{{&first, false}, {&second, false}, {&regenerated, true}} {
		fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
			var err error
			if step.isRenew {
				*step.view, err = fixture.resolver.RegenerateTaxDocumentAddress(ctx)
			} else {
				*step.view, err = fixture.resolver.TaxDocumentAddress(ctx)
			}
			if err != nil {
				test.Fatalf("tax document address: %s", err)
			}
		})
	}
	if !strings.HasPrefix(first.TaxDocumentAddress, "reader+taxes-") || !strings.HasSuffix(first.TaxDocumentAddress, "@example.com") || first.TaxDocumentAddress != second.TaxDocumentAddress {
		test.Errorf("first %+v, second %+v", first, second)
	}
	if regenerated.TaxDocumentAddress == first.TaxDocumentAddress || !strings.HasPrefix(regenerated.TaxDocumentAddress, "reader+taxes-") {
		test.Errorf("regenerated %+v", regenerated)
	}
}

// A tax year's settings are read as zeros before any are given, changed
// field by field, and counted by the tax year; another person reads none.
func TestTaxYearSettingFromTheAPI(test *testing.T) {
	fixture := newFinanceFixture(test, true)
	resolver := fixture.resolver
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		empty, err := resolver.TaxYearSetting(ctx, financeapi.TaxYearSettingArguments{TaxYear: 2026})
		if err != nil || empty.ChildCount != 0 || empty.OtherIncomeAmount != "0" {
			test.Fatalf("zeros before any are given: %+v %v", empty, err)
		}
		children, care := 2, "6000"
		if _, err := resolver.SetTaxYearSetting(ctx, financeapi.SetTaxYearSettingArguments{TaxYear: 2026, ChildCount: &children, DependentCareExpenseAmount: &care}); err != nil {
			test.Fatalf("SetTaxYearSetting: %s", err)
		}
		gains := "1500"
		saved, err := resolver.SetTaxYearSetting(ctx, financeapi.SetTaxYearSettingArguments{TaxYear: 2026, EstimatedLongTermGainAmount: &gains})
		if err != nil || saved.ChildCount != 2 || saved.DependentCareExpenseAmount != "6000.0000" || saved.EstimatedLongTermGainAmount != "1500.0000" {
			test.Fatalf("what is left out stays: %+v %v", saved, err)
		}
		isCleared := true
		if cleared, err := resolver.SetTaxYearSetting(ctx, financeapi.SetTaxYearSettingArguments{TaxYear: 2026, IsEstimatedGainCleared: &isCleared}); err != nil || cleared.EstimatedLongTermGainAmount != "" || cleared.ChildCount != 2 {
			test.Fatalf("the gains are forgotten, the rest kept: %+v %v", cleared, err)
		}
		note := "SSN 123-45-6789"
		if _, err := resolver.SetTaxYearSetting(ctx, financeapi.SetTaxYearSettingArguments{TaxYear: 2026, EstimatedGainNote: &note}); !errors.Is(err, api.ErrInvalidArguments) {
			test.Fatalf("a taxpayer number in the note is refused: %v", err)
		}
	})
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		summary, err := resolver.TaxYear(ctx, financeapi.TaxYearArguments{TaxYear: 2026})
		if err != nil || summary.TaxYearSetting == nil || summary.TaxYearSetting.ChildCount != 2 {
			test.Fatalf("the tax year carries its settings: %+v %v", summary, err)
		}
	})
	fixture.as(test, fixture.stranger, func(ctx context.Context, tx db.Transaction) {
		if setting, err := resolver.TaxYearSetting(ctx, financeapi.TaxYearSettingArguments{TaxYear: 2026}); err != nil || setting.ChildCount != 0 {
			test.Fatalf("another person's settings are their own: %+v %v", setting, err)
		}
	})
}
