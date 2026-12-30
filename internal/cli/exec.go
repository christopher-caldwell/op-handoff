package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/christopher-caldwell/op-handoff/internal/config"
	"github.com/christopher-caldwell/op-handoff/internal/vault"
)

const marker = "{file}"

// childExit carries a child's status out of Run after cleanup has happened.
type childExit struct{ code int }

func (c *childExit) Error() string { return "child exited" }

func watchSignals() (chan os.Signal, func()) {
	ch := make(chan os.Signal, 8)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	return ch, func() { signal.Stop(ch) }
}

func interrupted(s os.Signal) error {
	return &childExit{128 + int(s.(syscall.Signal))}
}

// await runs a fetch that may not honour cancellation, staying interruptible.
func await[T any](signals chan os.Signal, fetch func() (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		v, err := fetch()
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		return r.value, r.err
	case s := <-signals:
		var zero T
		return zero, interrupted(s)
	}
}

// childEnv drops every OP_ variable so no ambient 1Password credential is passed on.
func childEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "OP_") {
			env = append(env, kv)
		}
	}
	return append(env, extra...)
}

func runChild(e *Env, signals chan os.Signal, argv, env []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = e.Stdin, e.Stdout, e.Stderr
	select {
	case s := <-signals:
		return interrupted(s)
	default:
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return fail(127, "command not found")
		}
		return fail(126, "the command could not be executed")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case s := <-signals:
			_ = cmd.Process.Signal(s)
		case err := <-done:
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
					return &childExit{128 + int(status.Signal())}
				}
				return &childExit{exit.ExitCode()}
			}
			return err
		}
	}
}

var extension = regexp.MustCompile(`^\.[A-Za-z0-9]{1,8}$`)

type document struct {
	name string
	data []byte
}

func runWithFile(e *Env, in *invocation) (result error) {
	alias, err := aliasArg(in)
	if err != nil {
		return err
	}
	if strings.Contains(in.child[0], marker) {
		return fail(ExitRefused, "the secret file cannot be the program to run")
	}
	if !containsMarker(in.child[1:]) {
		return fail(ExitUsage, "the command needs a %s placeholder", marker)
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	d, ok := c.Documents[alias]
	if !ok {
		return fail(ExitConfig, "unknown document alias %q; see: op-handoff guide setup macos", alias)
	}

	signals, stop := watchSignals()
	defer stop()
	ctx := context.Background()
	doc, err := await(signals, func() (document, error) {
		var s vault.Store
		var err error
		if in.has("desktop") {
			s, err = operator(ctx, e, c)
		} else {
			s, err = machine(ctx, e, c.Signing, "signing")
		}
		if err != nil {
			return document{}, err
		}
		name, data, err := s.ReadDocument(ctx, d.Vault, d.Item)
		if err != nil {
			return document{}, fail(ExitRemote, "could not read document %q: %v", alias, err)
		}
		return document{name, data}, nil
	})
	if err != nil {
		return err
	}
	defer clear(doc.data)

	dir, err := os.MkdirTemp("", "op-handoff-")
	if err != nil {
		return fail(ExitFailure, "cannot create a private temporary directory")
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			result = fail(ExitFailure, "could not remove the temporary secret; delete the op-handoff-* directory in $TMPDIR")
		}
	}()
	if err := os.Chmod(dir, 0o700); err != nil {
		return fail(ExitFailure, "cannot protect the temporary directory")
	}
	ext := filepath.Ext(doc.name)
	if !extension.MatchString(ext) {
		ext = ""
	}
	path := filepath.Join(dir, "document"+ext)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fail(ExitFailure, "cannot create the temporary file")
	}
	_, werr := f.Write(doc.data)
	if err := errors.Join(werr, f.Close()); err != nil {
		return fail(ExitFailure, "cannot write the temporary file")
	}
	argv := []string{in.child[0]}
	for _, a := range in.child[1:] {
		argv = append(argv, strings.ReplaceAll(a, marker, path))
	}
	return runChild(e, signals, argv, childEnv())
}

func containsMarker(args []string) bool {
	for _, a := range args {
		if strings.Contains(a, marker) {
			return true
		}
	}
	return false
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

func runWithEnv(e *Env, in *invocation) error {
	alias, err := aliasArg(in)
	if err != nil {
		return err
	}
	name := in.flags["env"]
	if !envName.MatchString(name) || strings.HasPrefix(name, "OP_") {
		return fail(ExitUsage, "with-env needs --env <NAME> (a variable name not starting with OP_)")
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	g, ok := c.Grants[alias]
	if !ok || g.State != config.Active {
		return fail(ExitConfig, "no active grant %q; an operator must run: op-handoff grant", alias)
	}
	if g.Vault != c.AgentVault {
		return fail(ExitRefused, "the grant does not point at the configured agent vault")
	}
	signals, stop := watchSignals()
	defer stop()
	ctx := context.Background()
	value, err := await(signals, func() (string, error) {
		s, err := machine(ctx, e, c.Agent, "agent")
		if err != nil {
			return "", err
		}
		item, err := s.Get(ctx, g.Vault, g.Item)
		if err != nil {
			return "", fail(ExitRemote, "could not read grant %q: %v", alias, err)
		}
		for _, f := range item.Fields {
			if f.ID == vault.SecretFieldID && f.Type == vault.Concealed && !strings.ContainsRune(f.Value, 0) {
				return f.Value, nil
			}
		}
		return "", fail(ExitRemote, "grant %q has no usable credential field", alias)
	})
	if err != nil {
		return err
	}
	// exec keeps the last duplicate, so this overrides any inherited value.
	return runChild(e, signals, in.child, childEnv(name+"="+value))
}
