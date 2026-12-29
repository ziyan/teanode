package mailparse_test

import (
	"bytes"
	"testing"

	"github.com/ziyan/teanode/internal/util/mailparse"
)

var simpleCanonicalizerBodyTests = []struct {
	original  []string
	canonical string
}{
	{
		[]string{""},
		"\r\n",
	},
	{
		[]string{"\r\n"},
		"\r\n",
	},
	{
		[]string{"\r\n\r\n\r\n"},
		"\r\n",
	},
	{
		[]string{"Hey\r\n\r\n"},
		"Hey\r\n",
	},
	{
		[]string{"Hey\r\nHow r u?\r\n\r\n\r\n"},
		"Hey\r\nHow r u?\r\n",
	},
	{
		[]string{"Hey\r\n\r\nHow r u?"},
		"Hey\r\n\r\nHow r u?\r\n",
	},
	{
		[]string{"What about\nLF endings?\n\n"},
		"What about\r\nLF endings?\r\n",
	},
	{
		[]string{"\r\n", "\r", "\n"},
		"\r\n",
	},
	{
		[]string{"\r\n", "\r"},
		"\r\n\r\r\n",
	},
	{
		[]string{"\r\n", "\r", "\n", "hey\n", "\n"},
		"\r\n\r\nhey\r\n",
	},
}

func TestSimpleCanonicalizer_CanonicalBody(t *testing.T) {
	t.Parallel()

	canonicalizer, ok := mailparse.GetCanonicalizer(mailparse.CanonicalizationSimple)
	if !ok {
		t.Fatalf("failed to find canonicalizer")
	}

	var buffer bytes.Buffer
	for _, test := range simpleCanonicalizerBodyTests {
		buffer.Reset()

		wc := canonicalizer.CanonicalizeBody(&buffer)
		for _, chunk := range test.original {
			if _, err := wc.Write([]byte(chunk)); err != nil {
				t.Fatalf("expected no error while writing to simple body canonicalizer, got: %v", err)
			}
		}

		if err := wc.Close(); err != nil {
			t.Errorf("expected no error while closing simple body canonicalizer, got: %v", err)
		} else if canonicalBody := buffer.String(); canonicalBody != test.canonical {
			t.Errorf("expected canonical body for %q to be %q, but got %q", test.original, test.canonical, canonicalBody)
		}
	}
}

var relaxedCanonicalizerHeaderTests = []struct {
	original  string
	canonical string
}{
	{
		"SubjeCT: Your Name\r\n",
		"subject:Your Name\r\n",
	},
	{
		"Subject \t:\t Your Name\t \r\n",
		"subject:Your Name\r\n",
	},
	{
		"Subject \t:\t Kimi \t \r\n No \t\r\n Na Wa\r\n",
		"subject:Kimi No Na Wa\r\n",
	},
	{
		"Subject \t:\t Ki \tmi \t \r\n No \t\r\n Na Wa\r\n",
		"subject:Ki mi No Na Wa\r\n",
	},
}

func TestRelaxedCanonicalizer_CanonicalizeHeader(t *testing.T) {
	t.Parallel()

	canonicalizer, ok := mailparse.GetCanonicalizer(mailparse.CanonicalizationRelaxed)
	if !ok {
		t.Fatalf("failed to find canonicalizer")
	}

	for _, test := range relaxedCanonicalizerHeaderTests {
		if canonicalHeader := canonicalizer.CanonicalizeHeader(test.original); canonicalHeader != test.canonical {
			t.Errorf("expected relaxed canonical header to be %q but got %q", test.canonical, canonicalHeader)
		}
	}
}

var relaxedCanonicalizerBodyTests = []struct {
	original  string
	canonical string
}{
	{
		"",
		"",
	},
	{
		"\r\n",
		"",
	},
	{
		"\r\n\r\n\r\n",
		"",
	},
	{
		"Hey\r\n\r\n",
		"Hey\r\n",
	},
	{
		"Hey\r\nHow r u?\r\n\r\n\r\n",
		"Hey\r\nHow r u?\r\n",
	},
	{
		"Hey\r\n\r\nHow r u?",
		"Hey\r\n\r\nHow r u?\r\n",
	},
	{
		"Hey \t you!",
		"Hey you!\r\n",
	},
	{
		"Hey \t \r\nyou!",
		"Hey\r\nyou!\r\n",
	},
	{
		"Hey\r\n \t you!\r\n",
		"Hey\r\n you!\r\n",
	},
	{
		"Hey\r\n \t \r\n \r\n",
		"Hey\r\n",
	},
}

func TestRelaxedCanonicalizer_CanonicalBody(t *testing.T) {
	t.Parallel()

	canonicalizer, ok := mailparse.GetCanonicalizer(mailparse.CanonicalizationRelaxed)
	if !ok {
		t.Fatalf("failed to find canonicalizer")
	}

	var buffer bytes.Buffer
	for _, test := range relaxedCanonicalizerBodyTests {
		buffer.Reset()

		wc := canonicalizer.CanonicalizeBody(&buffer)
		if _, err := wc.Write([]byte(test.original)); err != nil {
			t.Errorf("expected no error while writing to relaxed body canonicalizer, got: %v", err)
		} else if err := wc.Close(); err != nil {
			t.Errorf("expected no error while closing relaxed body canonicalizer, got: %v", err)
		} else if canonicalBody := buffer.String(); canonicalBody != test.canonical {
			t.Errorf("expected canonical body for %q to be %q, but got %q", test.original, test.canonical, canonicalBody)
		}
	}
}

func TestRelaxedCanonicalizer_CanonicalBody_splitCRLF(t *testing.T) {
	t.Parallel()

	canonicalizer, ok := mailparse.GetCanonicalizer(mailparse.CanonicalizationRelaxed)
	if !ok {
		t.Fatalf("failed to find canonicalizer")
	}

	want := "line 1\r\nline 2\r\n"
	writes := [][]byte{
		[]byte("line 1\r"),
		[]byte("\nline 2"),
	}

	var buffer bytes.Buffer
	wc := canonicalizer.CanonicalizeBody(&buffer)
	for _, writeBytes := range writes {
		if _, err := wc.Write(writeBytes); err != nil {
			t.Errorf("expected no error while writing to relaxed body canonicalizer, got: %v", err)
		}
	}
	if err := wc.Close(); err != nil {
		t.Errorf("expected no error while closing relaxed body canonicalizer, got: %v", err)
	} else if canonicalBody := buffer.String(); canonicalBody != want {
		t.Errorf("expected canonical body to be %q, but got %q", want, canonicalBody)
	}
}
