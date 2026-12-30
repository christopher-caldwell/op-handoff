package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/christopher-caldwell/op-handoff/internal/cli"
	"github.com/christopher-caldwell/op-handoff/internal/config"
	"github.com/christopher-caldwell/op-handoff/internal/fixture"
	"github.com/christopher-caldwell/op-handoff/internal/guide"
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

type world struct {
	t      *testing.T
	state  *fixture.State
	tokens tokens
	dir    string
	tmp    string
	stdin  string
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, state: fixture.NewState(), tokens: tokens{}, dir: t.TempDir(), tmp: t.TempDir()}
	t.Setenv("XDG_CONFIG_HOME", w.dir)
	t.Setenv("TMPDIR", w.tmp)
	return w
}

func (w *world) run(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	open := func(_ context.Context, who, _ string) (vault.Store, error) { return w.state.Open(who) }
	code := cli.Run(&cli.Env{
		Version: "9.9.9", Stdin: strings.NewReader(w.stdin), Stdout: &out, Stderr: &errOut,
		Tokens: w.tokens, ServiceAccount: open, Desktop: open,
		PromptToken:    func() (string, error) { return "", errors.New("no terminal") },
		DesktopLibrary: func() bool { return false },
	}, args)
	return code, out.String(), errOut.String()
}

func (w *world) ok(args ...string) string {
	w.t.Helper()
	code, out, errOut := w.run(args...)
	if code != 0 {
		w.t.Fatalf("%v: exit %d: %s%s", args, code, out, errOut)
	}
	return out
}

func (w *world) expect(code int, args ...string) string {
	w.t.Helper()
	got, out, errOut := w.run(args...)
	if got != code {
		w.t.Fatalf("%v: exit %d, want %d: %s%s", args, got, code, out, errOut)
	}
	return out + errOut
}

func (w *world) lookup(vaultID, item, service string) string {
	path := filepath.Join(w.t.TempDir(), "lookup")
	body := "Fixture\n" + vaultID + "\n" + item + "\n" + service + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return path
}

// enrolled imports one document and enrolls both roles.
func enrolled(t *testing.T) *world {
	w := newWorld(t)
	w.ok("setup", "import", "app", "--lookup", w.lookup(fixture.SigningVault, fixture.DocumentItem, "Signing Item"))
	w.tokens["Signing Item"] = fixture.SigningToken
	w.ok("setup", "token", "--profile", "signing")
	w.ok("setup", "agent-vault", "--vault", "Agent API")
	w.stdin = fixture.AgentToken + "\n"
	w.ok("setup", "token", "--profile", "agent", "--token-stdin")
	return w
}

func (w *world) empty(dir string) {
	w.t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		w.t.Fatalf("temporary files left behind: %v %v", entries, err)
	}
}

var grantArgs = []string{"grant", "svc", "--from-vault", "Work", "--from-item", fixture.ServiceTitle, "--field", "api key"}

func TestWithFile(t *testing.T) {
	w := enrolled(t)
	t.Setenv("OP_SERVICE_ACCOUNT_TOKEN", "ambient")
	t.Setenv("OP_SESSION_x", "ambient")
	script := `cat "$1"; ls -l "$1" | cut -c1-10; ls -ld "$(dirname "$1")" | cut -c1-10; env | grep -c '^OP_' || true; echo "$2"`
	out := w.ok("with-file", "app", "--", "/bin/sh", "-c", script, "sh", "{file}", "--key={file}")
	for _, want := range []string{fixture.Key, "-rw-------", "drwx------", "\n0\n", "--key=" + w.tmp} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(out, "ops_") {
		t.Fatal("token reached the child")
	}
	w.empty(w.tmp)
	w.expect(7, "with-file", "app", "--", "/bin/sh", "-c", "exit 7", "{file}")
	w.empty(w.tmp)
	w.expect(127, "with-file", "app", "--", "no-such-command-here", "{file}")
	w.empty(w.tmp)
	w.expect(143, "with-file", "app", "--", "/bin/sh", "-c", "kill -TERM $$", "{file}")
	w.empty(w.tmp)
	w.expect(2, "with-file", "app", "--", "/bin/cat")
	w.expect(6, "with-file", "app", "--", "{file}")
	w.expect(3, "with-file", "other", "--", "/bin/cat", "{file}")
	w.ok("with-file", "app", "--desktop", "--", "/bin/cat", "{file}")
	w.empty(w.tmp)
}

func TestWithFileSignalCleansUp(t *testing.T) {
	w := enrolled(t)
	ready := filepath.Join(t.TempDir(), "ready")
	go func() {
		for range 500 {
			if _, err := os.Stat(ready); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()
	w.expect(143, "with-file", "app", "--", "/bin/sh", "-c", `: > "$1"; exec sleep 30`, "sh", ready, "{file}")
	w.empty(w.tmp)
}

func TestSetupImport(t *testing.T) {
	w := newWorld(t)
	path := w.lookup(fixture.SigningVault, fixture.DocumentItem, "Signing Item")
	w.ok("setup", "import", "app", "--lookup", path)
	w.ok("setup", "import", "app", "--lookup", path)
	w.expect(6, "setup", "import", "app", "--lookup", w.lookup(fixture.SigningVault, "other", "Signing Item"))
	w.expect(6, "setup", "import", "two", "--lookup", w.lookup(fixture.SigningVault, "other", "Different"))
	w.expect(3, "setup", "import", "three", "--lookup", w.lookup(fixture.SigningVault, "other", ""))
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	w.expect(6, "setup", "import", "app", "--lookup", path)

	cfg, _ := config.Path()
	info, err := os.Stat(cfg)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
	if err := os.Chmod(cfg, 0o644); err != nil {
		t.Fatal(err)
	}
	w.expect(3, "check", "--offline")
}

func TestTokenEnrollment(t *testing.T) {
	w := enrolled(t)
	// Roles cannot share a token, and a token seeing the other role is refused.
	w.stdin = fixture.SigningToken
	w.expect(6, "setup", "token", "--profile", "agent", "--token-stdin", "--replace-token")
	w.state.Access["ops_wide"] = []string{fixture.SigningVault, fixture.AgentVaultID}
	w.stdin = "ops_wide"
	w.expect(6, "setup", "token", "--profile", "signing", "--token-stdin", "--replace-token")
	w.expect(6, "setup", "token", "--profile", "agent", "--token-stdin", "--replace-token")
	w.state.Access["ops_unrelated_signing"] = []string{fixture.SigningVault, fixture.WorkVault}
	w.stdin = "ops_unrelated_signing"
	w.expect(6, "setup", "token", "--profile", "signing", "--token-stdin", "--replace-token")
	w.state.Access["ops_unrelated_agent"] = []string{fixture.AgentVaultID, fixture.WorkVault}
	w.stdin = "ops_unrelated_agent"
	w.expect(6, "setup", "token", "--profile", "agent", "--token-stdin", "--replace-token")
	// An existing item is never silently overwritten.
	w.expect(6, "setup", "token", "--profile", "signing", "--token-stdin")
	if w.tokens["Signing Item"] != fixture.SigningToken {
		t.Fatal("token changed")
	}
	cfg, _ := config.Path()
	data, err := os.ReadFile(cfg)
	if err != nil || bytes.Contains(data, []byte("ops_")) {
		t.Fatal("token in config", err)
	}
}

func TestCheck(t *testing.T) {
	w := enrolled(t)
	w.ok(grantArgs...)
	out := w.ok("check")
	for _, secret := range []string{"ops_", fixture.SigningVault, fixture.DocumentItem, fixture.ServiceItem, fixture.Secret} {
		if strings.Contains(out, secret) {
			t.Fatalf("check leaked %q: %s", secret, out)
		}
	}
	w.state.Access[fixture.SigningToken] = []string{fixture.SigningVault, fixture.AgentVaultID}
	w.expect(6, "check")
	w.ok("check", "--offline")
	w.state.Access[fixture.SigningToken] = []string{fixture.SigningVault}
	w.state.Items[fixture.SigningVault][0].Data = nil
	if out := w.expect(5, "check"); !strings.Contains(out, "Document is empty") {
		t.Fatal("check reported an empty Document as readable")
	}
}

func TestGrantLifecycle(t *testing.T) {
	w := enrolled(t)
	agent := func() []*fixture.Item { return w.state.Items[fixture.AgentVaultID] }

	w.ok(grantArgs...)
	w.ok(grantArgs...)
	if len(agent()) != 1 || len(agent()[0].Fields) != 1 || agent()[0].Fields[0].Type != vault.Concealed {
		t.Fatalf("unexpected managed items: %+v", agent())
	}
	out := w.ok("with-env", "svc", "--env", "API_KEY", "--", "/bin/sh", "-c", `printf %s "$API_KEY"`)
	if out != fixture.Secret {
		t.Fatalf("got %q", out)
	}
	writes := w.state.Writes
	w.ok("refresh", "svc")
	if w.state.Writes != writes {
		t.Fatal("unchanged refresh wrote")
	}
	w.state.Items[fixture.WorkVault][0].Fields[2].Value = "rotated"
	w.ok("refresh", "svc")
	if agent()[0].Fields[0].Value != "rotated" {
		t.Fatal("not refreshed")
	}

	// A different source under the same alias is refused.
	w.expect(5, "grant", "svc", "--from-vault", "Work", "--from-item", fixture.ServiceTitle, "--field", "missing")
	tags := agent()[0].Tags
	agent()[0].Tags = nil
	w.expect(6, "revoke", "svc")
	w.expect(6, "refresh", "svc")
	agent()[0].Tags = tags
	agent()[0].Archived = true
	w.expect(6, "refresh", "svc")

	w.ok("revoke", "svc")
	if len(agent()) != 0 {
		t.Fatal("not deleted")
	}
	w.expect(6, "revoke", "svc")
	if len(w.state.Items[fixture.WorkVault]) != 1 {
		t.Fatal("source touched")
	}
}

func TestGrantRefusals(t *testing.T) {
	w := enrolled(t)
	grant := func(v, item, field string) []string {
		return []string{"grant", "x", "--from-vault", v, "--from-item", item, "--field", field}
	}
	for _, field := range []string{"password", "username", "website"} {
		w.expect(6, grant("Work", fixture.ServiceTitle, field)...)
	}
	w.expect(6, grant("Release Signing", fixture.DocumentTitle, "api key")...)
	w.expect(6, grant("Agent API", "x", "api key")...)
	w.expect(6, "setup", "agent-vault", "--vault", "Private")
	w.expect(6, "setup", "agent-vault", "--vault", "Release Signing")
	// An unmanaged item with the alias title is left alone.
	w.state.Items[fixture.AgentVaultID] = []*fixture.Item{{ID: "manual", Title: "op-handoff: x"}}
	w.expect(6, grant("Work", fixture.ServiceTitle, "api key")...)
	w.expect(6, "revoke", "x")
	if len(w.state.Items[fixture.AgentVaultID]) != 1 || w.state.Writes != 0 {
		t.Fatal("something was written")
	}
}

func TestInterruptedGrantIsAdopted(t *testing.T) {
	w := enrolled(t)
	w.state.FailCreateAfter = true
	w.expect(5, grantArgs...)
	w.expect(3, "with-env", "svc", "--env", "K", "--", "/usr/bin/true")
	w.ok(grantArgs...)
	if n := len(w.state.Items[fixture.AgentVaultID]); n != 1 {
		t.Fatalf("%d items", n)
	}
	w.ok("revoke", "svc")
}

func TestInterruptedGrantCanBeRevoked(t *testing.T) {
	w := enrolled(t)
	w.state.FailCreateAfter = true
	w.expect(5, grantArgs...)
	w.ok("revoke", "svc")
	if len(w.state.Items[fixture.AgentVaultID]) != 0 {
		t.Fatal("orphan left")
	}
}

func TestUsageDoesNotEchoInput(t *testing.T) {
	w := newWorld(t)
	for _, args := range [][]string{{"ops_oops"}, {"guide", "ops_oops"}, {"setup", "token", "--token=ops_oops"}, {"check", "ops_oops"}} {
		if out := w.expect(2, args...); strings.Contains(out, "ops_oops") {
			t.Fatalf("echoed: %s", out)
		}
	}
}

func TestHelpAndGuide(t *testing.T) {
	w := newWorld(t)
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"check", "--help"}} {
		if !strings.Contains(w.ok(args...), "op-handoff guide") {
			t.Fatal("help does not lead to the guide")
		}
	}
	if w.ok("version") != "op-handoff 9.9.9\n" {
		t.Fatal("version")
	}
	if help := w.ok("guide", "--help"); !strings.Contains(help, "Usage: op-handoff guide") ||
		!strings.Contains(help, "op-handoff guide agents quickstart") || !strings.Contains(help, "op-handoff guide signing with-file") {
		t.Fatal("guide help should explain its own syntax and index the pages")
	}
	var index struct {
		Version string
		Topics  []guide.Page
	}
	if err := json.Unmarshal([]byte(w.ok("guide", "--format", "json")), &index); err != nil || index.Version != "9.9.9" {
		t.Fatal(err)
	}
	for _, p := range index.Topics {
		args := append([]string{"guide"}, strings.Fields(p.ID)...)
		if !strings.HasPrefix(w.ok(args...), "# ") {
			t.Fatal(p.ID)
		}
		var page struct{ Markdown string }
		if err := json.Unmarshal([]byte(w.ok(append(args, "--format=json")...)), &page); err != nil || page.Markdown == "" {
			t.Fatal(p.ID, err)
		}
		if strings.Contains(page.Markdown, "{{") {
			t.Fatal("unexpanded placeholder in " + p.ID)
		}
	}
	w.ok("guide", "grants")
	w.expect(2, "guide", "nope")
	code, out, diagnostic := w.run("guide", "nope", "--format", "json")
	var problem struct{ Error string }
	if code != 2 || out != "" || json.Unmarshal([]byte(diagnostic), &problem) != nil || problem.Error == "" {
		t.Fatal("unknown JSON guide topic should return one structured error on stderr")
	}
	w.expect(2, "guide", "--format", "xml")
	// Every embedded action page is indexed. index.md is the index introduction.
	files, _ := filepath.Glob("../guide/docs/*.md")
	if len(files)-1 != len(index.Topics) {
		t.Fatalf("%d files, %d topics", len(files), len(index.Topics))
	}
}

func TestGuideLeavesConfigUntouched(t *testing.T) {
	w := newWorld(t)
	path, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}
	w.ok("guide", "--format", "json")
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("guide created a config directory", err)
	}
	if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	invalid := []byte("not a config")
	if err := os.WriteFile(path, invalid, 0o600); err != nil {
		t.Fatal(err)
	}
	w.ok("guide", "agents", "quickstart")
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, invalid) {
		t.Fatal("guide changed the config", err)
	}
}

// Every op-handoff example in the docs, help and README must parse.
func TestDocsMatchCLI(t *testing.T) {
	var help bytes.Buffer
	cli.Help(&help, "x")
	texts := map[string]string{"help": help.String()}
	_ = filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && strings.HasPrefix(d.Name(), ".") && d.Name() != ".." {
			return filepath.SkipDir
		}
		if err == nil && strings.HasSuffix(path, ".md") && !strings.Contains(path, "dist") {
			data, _ := os.ReadFile(path)
			texts[path] = string(data)
		}
		return nil
	})
	inline := regexp.MustCompile("`(op-handoff [^`]+)`")
	count := 0
	for name, text := range texts {
		var examples []string
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimSpace(line); strings.HasPrefix(line, "op-handoff ") && name != "help" {
				examples = append(examples, line)
			} else if name == "help" && (strings.HasPrefix(line, "op-handoff setup import smaller") || strings.HasPrefix(line, "op-handoff check") || strings.HasPrefix(line, "op-handoff with-file smaller") || strings.HasPrefix(line, "op-handoff guide")) {
				examples = append(examples, line)
			}
		}
		for _, m := range inline.FindAllStringSubmatch(text, -1) {
			examples = append(examples, m[1])
		}
		for _, ex := range examples {
			// Placeholders and bare command mentions are not runnable examples.
			if strings.ContainsAny(ex, "[|") || strings.HasPrefix(ex, "op-handoff {{") {
				continue
			}
			argv := shellFields(ex)[1:]
			if len(argv) == 0 || strings.HasPrefix(argv[0], "<") || ex == "op-handoff grant" {
				continue
			}
			cmd, _, err := cli.Parse(argv)
			if err != nil {
				t.Errorf("%s: %q: %v", name, ex, err)
				continue
			}
			count++
			if cmd.Name == "guide" && !strings.Contains(ex, "<") {
				var topic []string
				for _, a := range argv[1:] {
					if strings.HasPrefix(a, "--") {
						break
					}
					topic = append(topic, a)
				}
				if _, err := guide.Render(strings.Join(topic, " "), "markdown", "x"); err != nil {
					t.Errorf("%s: %q: %v", name, ex, err)
				}
			}
		}
	}
	if count < 30 {
		t.Fatalf("only %d examples checked", count)
	}
}

func shellFields(s string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`"[^"]*"|\S+`).FindAllString(s, -1) {
		out = append(out, strings.Trim(m, `"`))
	}
	return out
}
