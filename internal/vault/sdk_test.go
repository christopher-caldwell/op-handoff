package vault

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// Loads the real embedded core. A malformed token fails locally, with no network.
func TestEmbeddedCoreLoads(t *testing.T) {
	if err := CheckEmbeddedCore(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}
}

func TestRedaction(t *testing.T) {
	in := errors.New("bad ops_abc123 item abcdefghij0123456789klmnop user a@b.co at https://x.1password.com/y named Acme")
	got := safeError(in, []string{"Acme"}).Error()
	for _, leak := range []string{"ops_abc", "abcdefghij0123456789klmnop", "a@b.co", "1password.com", "Acme"} {
		if strings.Contains(got, leak) {
			t.Fatalf("%q leaked in %q", leak, got)
		}
	}
}
