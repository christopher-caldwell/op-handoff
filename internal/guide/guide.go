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
		p.Command = "op-handoff guide " + p.ID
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
		return "", fmt.Errorf("unknown guide topic; run: op-handoff guide")
	}
	if format == "json" {
		return encode(map[string]any{"schema": 1, "version": version, "tool": "op-handoff", "topics": matches})
	}
	var b strings.Builder
	if query == "" {
		intro, err := body("index", version)
		if err != nil {
			return "", err
		}
		b.WriteString(intro)
	} else {
		fmt.Fprintf(&b, "# op-handoff %s guide · %s\n\n", version, query)
	}
	for _, p := range matches {
		fmt.Fprintf(&b, "- `%s` - %s\n", p.Command, p.Summary)
	}
	return b.String(), nil
}

func encode(v any) (string, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	return string(data) + "\n", err
}
