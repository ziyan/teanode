package routing

import (
	"errors"
	"testing"

	"github.com/ziyan/teanode/internal/api"
)

func TestValidateLocales(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		defaultLocale string
		locales       []string
		ok            bool
	}{
		"nothing":             {"", nil, true},
		"defaultOnly":         {"en", nil, true},
		"translations":        {"en", []string{"zh-CN", "ja"}, true},
		"badDefault":          {"English", nil, false},
		"badTranslation":      {"en", []string{"zh CN"}, false},
		"repeatedDifferently": {"en", []string{"zh-CN", "zh_cn"}, false},
		"sameAsDefault":       {"en", []string{"EN"}, false},
	} {
		testCase := testCase
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := validateLocales(testCase.defaultLocale, testCase.locales)
			if (err == nil) != testCase.ok {
				t.Fatalf("expected ok=%v, got %v", testCase.ok, err)
			}
			if err != nil && !errors.Is(err, api.ErrInvalidArguments) {
				t.Errorf("expected an invalid arguments error, got %v", err)
			}
		})
	}
}
