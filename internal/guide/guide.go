// Package guide serves the documentation embedded in the binary.
package guide

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed docs/*.md
var docs embed.FS

// Page IDs are "topic subtopic"; the file is docs/topic-subtopic.md.
type Page struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Command string `json:"command"`
}

var pages = []Page{
	{ID: "agents quickstart", Title: "Quickstart for agents", Summary: "What an agent may run, and what needs a person"},
	{ID: "install macos", Title: "Install on macOS", Summary: "Verify the archive and install to ~/.local/bin"},
	{ID: "setup macos", Title: "Set up a Mac", Summary: "Enroll with an existing token and import lookups"},
	{ID: "signing with-file", Title: "Sign with a Document", Summary: "Run a command against a temporary key file"},
	{ID: "grants grant", Title: "Grant an API field", Summary: "Operator: copy one field into the agent vault"},
	{ID: "grants refresh", Title: "Refresh a grant", Summary: "Operator: re-copy a rotated value"},
	{ID: "grants revoke", Title: "Revoke a grant", Summary: "Operator: delete the managed copy"},
	{ID: "grants use", Title: "Use a granted field", Summary: "Agent: run a command with the value in a variable"},
	{ID: "reference auth", Title: "Authentication", Summary: "Machine and interactive sign-in, and what is stored"},
	{ID: "reference config", Title: "Configuration", Summary: "File locations and format"},
	{ID: "reference exit-codes", Title: "Exit codes", Summary: "Stable status codes"},
	{ID: "reference limitations", Title: "Limitations", Summary: "What this tool does not protect against"},
	{ID: "troubleshooting recovery", Title: "Recovery", Summary: "Fixes for common failures"},
}

func Pages() []Page {
	out := make([]Page, len(pages))
	for i, p := range pages {
		p.Command = "op-local guide " + p.ID
		out[i] = p
	}
	return out
}

func body(id, version string) (string, error) {
	data, err := docs.ReadFile("docs/" + strings.Replace(id, " ", "-", 1) + ".md")
	return strings.ReplaceAll(string(data), "{{version}}", version), err
}

// Render returns the index (empty query), a topic listing, or one page.
func Render(query, format, version string) (string, error) {
	var matches []Page
	for _, p := range Pages() {
		if p.ID == query {
			text, err := body(p.ID, version)
			if err != nil {
				return "", err
			}
			if format == "json" {
				return encode(map[string]any{"schema": 1, "version": version, "page": p, "markdown": text})
			}
			return text, nil
		}
		if query == "" || strings.HasPrefix(p.ID, query+" ") {
			matches = append(matches, p)
		}
	}
	if len(matches) == 0 {
		// The query is not echoed: it could be a pasted secret.
		return "", fmt.Errorf("unknown guide topic; run: op-local guide")
	}
	if format == "json" {
		return encode(map[string]any{"schema": 1, "version": version, "tool": "op-local", "topics": matches})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# op-local %s guide\n\n", version)
	for _, p := range matches {
		fmt.Fprintf(&b, "- `%s` - %s\n", p.Command, p.Summary)
	}
	if query == "" {
		b.WriteString(`
Start with ` + "`op-local guide agents quickstart`" + `.

- Canonical: ` + "`op-local with-file smaller-talk -- minisign -S -s {file} -m app.dmg`" + `
- Config: ` + "`${XDG_CONFIG_HOME:-~/.config}/op-local/config.json`" + `; tokens live only in the macOS Keychain
- Unattended commands use a service-account token; grant, refresh and revoke need a person at the 1Password app
- Exit codes: 0 ok, 1 failure, 2 usage, 3 config, 4 auth, 5 1Password, 6 refused; child status passes through
- Add ` + "`--format json`" + ` for structured output
`)
	}
	return b.String(), nil
}

func encode(v any) (string, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	return string(data) + "\n", err
}
