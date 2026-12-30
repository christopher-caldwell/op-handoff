package keychain

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Uses a disposable keychain file, never the login keychain.
func TestDisposableKeychain(t *testing.T) {
	if os.Getenv("OP_HANDOFF_KEYCHAIN_TEST") != "1" {
		t.Skip("set OP_HANDOFF_KEYCHAIN_TEST=1 to run against a disposable keychain")
	}
	path := filepath.Join(t.TempDir(), "disposable.keychain-db")
	security := func(args ...string) {
		if out, err := exec.Command(securityTool, args...).CombinedOutput(); err != nil {
			t.Fatalf("security %s: %v %s", args[0], err, out)
		}
	}
	security("create-keychain", "-p", "disposable", path)
	t.Cleanup(func() { security("delete-keychain", path) })
	security("unlock-keychain", "-p", "disposable", path)

	k := Keychain{File: path}
	const service = "op-handoff disposable test"
	if ok, err := k.Exists(service); ok || err != nil {
		t.Fatal(ok, err)
	}
	first := "ops_" + strings.Repeat("A1_-", 300)
	if err := k.Set(service, first, false); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Get(service); err != nil || got != first {
		t.Fatal("round trip failed", err)
	}
	if err := k.Set(service, "ops_second", false); err == nil {
		t.Fatal("overwrote without replace")
	}
	if got, _ := k.Get(service); got != first {
		t.Fatal("value changed")
	}
	if err := k.Set(service, "ops_second", true); err != nil {
		t.Fatal(err)
	}
	longest := "ops_" + strings.Repeat("b", maxToken-4)
	if err := k.Set(service, longest, true); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsUnsafeInput(t *testing.T) {
	for _, s := range []string{"", "a\"b", "a\nb", `a\b`} {
		if ValidName(s) {
			t.Fatalf("name %q accepted", s)
		}
	}
	for _, s := range []string{"", "ops_", "ops_a b", "ops_a\"", "ops_a\nx", "abc", "ops_" + strings.Repeat("a", maxToken)} {
		if ValidToken(s) {
			t.Fatalf("token %.12q accepted", s)
		}
	}
}
