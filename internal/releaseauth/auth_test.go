package releaseauth

import "testing"

func TestPolicy(t *testing.T) {
	if _, err := PublicKey(); err != nil {
		t.Fatal(err)
	}
	if k, err := parseKey("legacy-sha256"); err != nil || k != nil {
		t.Fatal("invalid legacy policy")
	}
	for _, v := range []string{"", "legacy", "YWJj", "?"} {
		if _, err := parseKey(v); err == nil {
			t.Fatal("accepted malformed key")
		}
	}
}
