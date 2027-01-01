package auth

import "testing"

func TestTokenIDOf(t *testing.T) {
	t.Parallel()
	id := "01m1mx8xtz83gqrecae4pp00yt"
	token := "tnt_" + id + "abcdefghijklmnop" + "0123456789abcdef"
	if got := tokenIdOf(token); got != id {
		t.Errorf("tokenIdOf = %q, want %q", got, id)
	}
	for _, bad := range []string{"", "tnt_short", "tns_" + id + "abcdefghijklmnop0123456789abcdef", id} {
		if got := tokenIdOf(bad); got != "" {
			t.Errorf("tokenIdOf(%q) = %q, want nothing", bad, got)
		}
	}
}
