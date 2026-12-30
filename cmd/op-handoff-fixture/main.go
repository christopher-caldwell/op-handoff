// Command op-handoff-fixture runs the real CLI against a disposable in-memory
// 1Password and Keychain. It is for demonstrations and is never packaged.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/christopher-caldwell/op-handoff/internal/cli"
	"github.com/christopher-caldwell/op-handoff/internal/fixture"
	"github.com/christopher-caldwell/op-handoff/internal/vault"
)

type tokens map[string]string

func (t tokens) Exists(s string) (bool, error) { _, ok := t[s]; return ok, nil }
func (t tokens) Get(s string) (string, error)  { return t[s], nil }
func (t tokens) Set(s, v string, replace bool) error {
	if _, ok := t[s]; ok && !replace {
		return errors.New("exists")
	}
	t[s] = v
	return nil
}

type saved struct {
	State  *fixture.State
	Tokens tokens
}

func main() {
	dir := os.Getenv("OP_HANDOFF_FIXTURE_DIR")
	if !filepath.IsAbs(dir) || os.Getenv("XDG_CONFIG_HOME") == "" {
		fmt.Fprintln(os.Stderr, "set OP_HANDOFF_FIXTURE_DIR and XDG_CONFIG_HOME to disposable absolute directories")
		os.Exit(2)
	}
	path := filepath.Join(dir, "fixture.json")
	s := saved{fixture.NewState(), tokens{}}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &s); err != nil {
			os.Exit(1)
		}
	}
	open := func(_ context.Context, who, _ string) (vault.Store, error) { return s.State.Open(who) }
	code := cli.Run(&cli.Env{
		Version: "fixture", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Tokens: s.Tokens, ServiceAccount: open, Desktop: open,
		PromptToken:    func() (string, error) { return "", errors.New("use --token-stdin") },
		DesktopLibrary: func() bool { return false },
	}, os.Args[1:])
	data, _ := json.Marshal(s)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		os.Exit(1)
	}
	os.Exit(code)
}
