package financejobs

import (
	"testing"

	"github.com/ziyan/teanode/internal/models"
)

// A W-2c is recorded as a corrected W-2, whatever the model called it.
func TestTaxFormAnswerFoldsCorrectedW2IntoACorrection(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"W-2c", "w2c"} {
		taxForm := (&taxFormAnswer{TaxFormKind: kind, TaxYear: 2025}).taxForm()
		if taxForm.TaxFormKind != models.TaxFormKindW2 || !taxForm.IsCorrected {
			t.Errorf("%s: %+v", kind, taxForm)
		}
	}
	if taxForm := (&taxFormAnswer{TaxFormKind: "W-2", TaxYear: 2025}).taxForm(); taxForm.IsCorrected {
		t.Errorf("a W-2 is not a correction: %+v", taxForm)
	}
}

// A 1099's kind is read however the model writes it.
func TestTaxFormAnswerReads1099Kinds(t *testing.T) {
	t.Parallel()
	for written, kind := range map[string]models.TaxFormKind{"1099-INT": models.TaxFormKind1099Int, "Form 1099-DIV": models.TaxFormKind1099Div, "1099B": models.TaxFormKind1099B, "1099_b": models.TaxFormKind1099B} {
		if taxForm := (&taxFormAnswer{TaxFormKind: written, TaxYear: 2025}).taxForm(); taxForm.TaxFormKind != kind {
			t.Errorf("%s: %s", written, taxForm.TaxFormKind)
		}
	}
	answer := &taxFormAnswer{TaxFormKind: "1099-INT", TaxYear: 2025, TaxFormEntries: []taxFormAnswerEntry{{BoxCode: "1", Amount: "6.35"}, {BoxCode: "2", Amount: "0.00"}, {BoxCode: "3", Amount: "0"}}}
	if taxForm := answer.taxForm(); len(taxForm.TaxFormEntries) != 1 || taxForm.TaxFormEntries[0].EntryNumber != 1 {
		t.Errorf("boxes of nothing are left out: %+v", taxForm.TaxFormEntries)
	}
}
