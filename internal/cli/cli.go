// Package cli implements the op-handoff commands over injectable dependencies.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/christopher-caldwell/op-handoff/internal/vault"
)

// Exit codes. A child command's own status is passed through unchanged.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
	ExitConfig  = 3
	ExitAuth    = 4
	ExitRemote  = 5
	ExitRefused = 6
)

type Tokens interface {
	Exists(service string) (bool, error)
	Get(service string) (string, error)
	Set(service, token string, replace bool) error
}

type Env struct {
	Version        string
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Tokens         Tokens
	ServiceAccount func(ctx context.Context, token, version string) (vault.Store, error)
	Desktop        func(ctx context.Context, account, version string) (vault.Store, error)
	// PromptToken reads a token from a terminal without echo.
	PromptToken func() (string, error)
	// DesktopLibrary reports whether the 1Password app's SDK library is installed.
	DesktopLibrary func() bool
}

type exitError struct {
	code     int
	err      error
	reported bool
}

func (e *exitError) Error() string { return e.err.Error() }

func fail(code int, format string, a ...any) error {
	return &exitError{code: code, err: fmt.Errorf(format, a...)}
}

func wrap(code int, err error) error {
	if err == nil {
		return nil
	}
	var e *exitError
	if errors.As(err, &e) {
		return err
	}
	return &exitError{code: code, err: err}
}

// Command describes one CLI form. Help text and documentation tests use it.
type Command struct {
	Name    string // one or two words
	Usage   string
	Summary string
	Args    int             // positional arguments
	Flags   map[string]bool // flag name -> takes a value
	Child   bool            // requires "-- command ..."
	run     func(*Env, *invocation) error
}

type invocation struct {
	args  []string
	flags map[string]string
	child []string
}

func (i *invocation) has(f string) bool { _, ok := i.flags[f]; return ok }

func Commands() []Command {
	b, v := false, true
	return []Command{
		{Name: "guide", Usage: "guide [topic [subtopic]] [--format markdown|json]", Summary: "Read the built-in documentation (start here)", Args: -1, Flags: map[string]bool{"format": v}, run: runGuide},
		{Name: "setup import", Usage: "setup import <alias> --lookup <file> [--keychain-service <name>] [--replace]", Summary: "Add a document alias from a four-line lookup file", Args: 1, Flags: map[string]bool{"lookup": v, "keychain-service": v, "replace": b}, run: runImport},
		{Name: "setup token", Usage: "setup token --profile signing|agent [--keychain-service <name>] [--token-stdin] [--replace-token]", Summary: "Enroll this Mac with an existing service-account token", Flags: map[string]bool{"profile": v, "keychain-service": v, "token-stdin": b, "replace-token": b}, run: runToken},
		{Name: "setup account", Usage: "setup account --account <name>", Summary: "Set the 1Password desktop account for operator commands", Flags: map[string]bool{"account": v}, run: runAccount},
		{Name: "setup agent-vault", Usage: "setup agent-vault --vault <name-or-id>", Summary: "Choose the custom vault that receives granted fields", Flags: map[string]bool{"vault": v}, run: runAgentVault},
		{Name: "check", Usage: "check [--offline] [--self-test]", Summary: "Report safe status for this Mac", Flags: map[string]bool{"offline": b, "self-test": b}, run: runCheck},
		{Name: "with-file", Usage: "with-file <alias> [--desktop] -- <command> [args with {file}]", Summary: "Run a command against a temporary copy of a Document", Args: 1, Flags: map[string]bool{"desktop": b}, Child: true, run: runWithFile},
		{Name: "with-env", Usage: "with-env <grant> --env <NAME> -- <command> [args]", Summary: "Run a command with a granted field in one variable", Args: 1, Flags: map[string]bool{"env": v}, Child: true, run: runWithEnv},
		{Name: "grant", Usage: "grant <alias> --from-vault <v> --from-item <i> --field <f> [--section <s>]", Summary: "Operator: copy one field into the agent vault", Args: 1, Flags: map[string]bool{"from-vault": v, "from-item": v, "field": v, "section": v}, run: runGrant},
		{Name: "refresh", Usage: "refresh <alias>", Summary: "Operator: re-copy the source field", Args: 1, run: runRefresh},
		{Name: "revoke", Usage: "revoke <alias>", Summary: "Operator: delete the managed copy", Args: 1, run: runRevoke},
		{Name: "version", Usage: "version", Summary: "Print the version", run: func(e *Env, _ *invocation) error {
			fmt.Fprintf(e.Stdout, "op-handoff %s\n", e.Version)
			return nil
		}},
	}
}

// Parse resolves argv into a command. It performs no side effects.
func Parse(argv []string) (Command, *invocation, error) {
	var cmd Command
	words := 0
	for _, c := range Commands() {
		parts := strings.Fields(c.Name)
		if len(argv) >= len(parts) && slices.Equal(argv[:len(parts)], parts) && len(parts) > words {
			cmd, words = c, len(parts)
		}
	}
	if words == 0 {
		// Unknown input is not echoed: it could be a pasted secret.
		return cmd, nil, fail(ExitUsage, "unknown command; run: op-handoff help")
	}
	in := &invocation{flags: map[string]string{}}
	rest := argv[words:]
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		if a == "--" {
			if !cmd.Child {
				return cmd, nil, usage(cmd)
			}
			in.child = rest[i+1:]
			break
		}
		if !strings.HasPrefix(a, "-") {
			in.args = append(in.args, a)
			continue
		}
		name, value, inline := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		takesValue, known := cmd.Flags[name]
		if !strings.HasPrefix(a, "--") || !known || in.has(name) || (inline && !takesValue) {
			return cmd, nil, usage(cmd)
		}
		if takesValue && !inline {
			if i+1 >= len(rest) || strings.HasPrefix(rest[i+1], "--") {
				return cmd, nil, usage(cmd)
			}
			i++
			value = rest[i]
		}
		in.flags[name] = value
	}
	if (cmd.Args >= 0 && len(in.args) != cmd.Args) || (cmd.Child && len(in.child) == 0) {
		return cmd, nil, usage(cmd)
	}
	return cmd, in, nil
}

func usage(c Command) error { return fail(ExitUsage, "usage: op-handoff %s", c.Usage) }

func Help(w io.Writer, version string) {
	fmt.Fprintf(w, "op-handoff %s - use 1Password Documents and API fields without the op CLI\n\nCommands:\n", version)
	for _, c := range Commands() {
		fmt.Fprintf(w, "  op-handoff %s\n      %s\n", c.Usage, c.Summary)
	}
	fmt.Fprint(w, `
Start here (works offline, without 1Password):
  op-handoff guide
  op-handoff guide agents quickstart
  op-handoff guide --format json

Examples:
  op-handoff setup import smaller-talk --lookup ~/.config/smaller-talk/1password-signing-key
  op-handoff check
  op-handoff with-file smaller-talk -- minisign -S -s {file} -m app.dmg

Config:  ${XDG_CONFIG_HOME:-~/.config}/op-handoff/config.json (private, no secrets)
Tokens:  macOS login Keychain only
Auth:    unattended commands use a Keychain service-account token;
         grant, refresh, revoke and --desktop ask the 1Password app
Exit:    0 ok, 1 failure, 2 usage, 3 config, 4 auth, 5 1Password, 6 refused;
         with-file and with-env return the child's status
`)
}

// Run executes one command and returns the process exit code.
func Run(e *Env, argv []string) int {
	switch {
	case len(argv) == 0 || argv[0] == "help" || argv[0] == "--help" || argv[0] == "-h":
		Help(e.Stdout, e.Version)
		return ExitOK
	case argv[0] == "--version":
		argv = []string{"version"}
	}
	if n := len(argv); n > 1 {
		if i := slices.Index(argv, "--help"); i > 0 && !slices.Contains(argv[:i], "--") {
			if argv[0] != "guide" {
				Help(e.Stdout, e.Version)
				return ExitOK
			}
			fmt.Fprintln(e.Stdout, "Usage: op-handoff guide [topic [subtopic]] [--format markdown|json]")
			fmt.Fprintln(e.Stdout)
			argv = []string{"guide"}
		}
	}
	cmd, in, err := Parse(argv)
	if err == nil {
		err = cmd.run(e, in)
	}
	if err == nil {
		return ExitOK
	}
	var child *childExit
	if errors.As(err, &child) {
		return child.code
	}
	var x *exitError
	if errors.As(err, &x) {
		if !x.reported {
			fmt.Fprintf(e.Stderr, "op-handoff: %v\n", err)
		}
		return x.code
	}
	fmt.Fprintf(e.Stderr, "op-handoff: %v\n", err)
	return ExitFailure
}
