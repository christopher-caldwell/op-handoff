package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/christopher-caldwell/op-handoff/internal/config"
	"github.com/christopher-caldwell/op-handoff/internal/vault"
)

const markerPrefix = "op-handoff-grant-"

func title(alias string) string { return "op-handoff: " + alias }

// sourceValue reads exactly the mapped field, and nothing else is copied.
func sourceValue(ctx context.Context, s vault.Store, g config.Grant) (string, error) {
	item, err := s.Get(ctx, g.SourceVault, g.SourceItem)
	if err != nil {
		return "", fail(ExitRemote, "could not read the source item: %v", err)
	}
	for _, f := range item.Fields {
		if f.ID == g.SourceField && f.Section == g.SourceSection {
			return f.Value, copyable(f)
		}
	}
	return "", fail(ExitRemote, "the source field no longer exists")
}

func copyable(f vault.Field) error {
	if f.ID == "password" || f.ID == "username" || f.ID == "notesPlain" {
		return fail(ExitRefused, "login passwords, usernames and notes are not copied; put the API credential in its own field")
	}
	if f.Type != vault.Concealed && f.Type != vault.Text {
		return fail(ExitRefused, "only a concealed or text field can be granted")
	}
	if f.Value == "" {
		return fail(ExitRefused, "the source field is empty")
	}
	return nil
}

// managed finds the grant's item and confirms op-handoff owns it.
func managed(ctx context.Context, s vault.Store, g config.Grant) (vault.Summary, bool, error) {
	list, err := s.Items(ctx, g.Vault)
	if err != nil {
		return vault.Summary{}, false, fail(ExitRemote, "could not list the agent vault: %v", err)
	}
	var marked []vault.Summary
	for _, it := range list {
		tagged := slices.Contains(it.Tags, g.Marker)
		if g.Item != "" && it.ID == g.Item {
			if !tagged {
				return vault.Summary{}, false, fail(ExitRefused, "the mapped item lost its ownership tag; it is treated as unmanaged and left alone")
			}
			return it, true, nil
		}
		if tagged {
			marked = append(marked, it)
		}
	}
	if g.Item == "" && len(marked) == 1 {
		return marked[0], true, nil
	}
	if len(marked) > 0 {
		return vault.Summary{}, false, fail(ExitRefused, "unexpected item(s) carry this grant's tag; inspect the agent vault by hand")
	}
	return vault.Summary{}, false, nil
}

func requireAgentVault(ctx context.Context, s vault.Store, c *config.Config) error {
	v, err := selectVault(ctx, s, c.AgentVault)
	if err != nil {
		return err
	}
	if !v.Custom {
		return fail(ExitRefused, "the agent vault must be a custom vault")
	}
	return nil
}

func runGrant(e *Env, in *invocation) error {
	alias, err := aliasArg(in)
	if err != nil {
		return err
	}
	for _, f := range []string{"from-vault", "from-item", "field"} {
		if in.flags[f] == "" {
			return fail(ExitUsage, "grant needs --from-vault, --from-item and --field")
		}
	}
	c, unlock, err := lockedConfig()
	if err != nil {
		return err
	}
	defer unlock()
	if c.AgentVault == "" {
		return fail(ExitConfig, "no agent vault is set; run: op-handoff setup agent-vault --vault <name>")
	}
	ctx := context.Background()
	s, err := operator(ctx, e, c)
	if err != nil {
		return err
	}
	if err := requireAgentVault(ctx, s, c); err != nil {
		return err
	}
	src, err := selectVault(ctx, s, in.flags["from-vault"])
	if err != nil {
		return err
	}
	if src.ID == c.AgentVault {
		return fail(ExitRefused, "the source is already in the agent vault")
	}
	if slices.ContainsFunc(mapValues(c.Documents), func(d config.Document) bool { return d.Vault == src.ID }) {
		return fail(ExitRefused, "fields from a signing vault are never granted to agents")
	}
	itemID, err := selectItem(ctx, s, src.ID, in.flags["from-item"])
	if err != nil {
		return err
	}
	item, err := s.Get(ctx, src.ID, itemID)
	if err != nil {
		return fail(ExitRemote, "could not read the source item: %v", err)
	}
	var found []vault.Field
	for _, f := range item.Fields {
		sec := in.flags["section"]
		if (f.ID == in.flags["field"] || f.Title == in.flags["field"]) && (sec == "" || f.Section == sec || f.SectionTitle == sec) {
			found = append(found, f)
		}
	}
	if len(found) != 1 {
		return fail(ExitRemote, "%d fields match; select exactly one by ID or title, adding --section if needed", len(found))
	}
	if err := copyable(found[0]); err != nil {
		return err
	}
	want := config.Grant{
		State: config.Pending, SourceVault: src.ID, SourceItem: itemID,
		SourceSection: found[0].Section, SourceField: found[0].ID, Vault: c.AgentVault,
	}

	g, exists := c.Grants[alias]
	if exists {
		same := g.SourceVault == want.SourceVault && g.SourceItem == want.SourceItem &&
			g.SourceSection == want.SourceSection && g.SourceField == want.SourceField && g.Vault == want.Vault
		if !same {
			return fail(ExitRefused, "alias %q already grants a different field; revoke it first", alias)
		}
		if g.State == config.Active {
			_, ok, err := managed(ctx, s, g)
			if err != nil {
				return err
			}
			if !ok {
				return fail(ExitRefused, "the managed copy is missing; run: op-handoff revoke %s, then grant again", alias)
			}
			fmt.Fprintf(e.Stdout, "%q is already granted; nothing changed (use refresh to re-copy)\n", alias)
			return nil
		}
	} else {
		list, err := s.Items(ctx, c.AgentVault)
		if err != nil {
			return fail(ExitRemote, "could not list the agent vault: %v", err)
		}
		if slices.ContainsFunc(list, func(it vault.Summary) bool { return it.Title == title(alias) }) {
			return fail(ExitRefused, "the agent vault already has an item titled %q that this Mac does not manage", title(alias))
		}
		random := make([]byte, 16)
		if _, err := rand.Read(random); err != nil {
			return fail(ExitFailure, "cannot generate an ownership tag")
		}
		g = want
		g.Marker = markerPrefix + hex.EncodeToString(random)
		// Record intent before creating, so an interrupted run is adopted, not duplicated.
		c.Grants[alias] = g
		if err := c.Save(); err != nil {
			return wrap(ExitConfig, err)
		}
	}

	existing, ok, err := managed(ctx, s, g)
	if err != nil {
		return err
	}
	value := found[0].Value
	if ok {
		if existing.Archived {
			return fail(ExitRefused, "the managed copy is archived; run: op-handoff revoke %s, then grant again", alias)
		}
		if err := s.SetSecret(ctx, g.Vault, existing.ID, value); err != nil {
			return fail(ExitRemote, "could not update the managed copy: %v", err)
		}
		g.Item = existing.ID
	} else {
		g.Item, err = s.CreateSecret(ctx, g.Vault, title(alias), []string{g.Marker}, value)
		if err != nil {
			return fail(ExitRemote, "could not create the managed copy (rerunning is safe): %v", err)
		}
	}
	g.State = config.Active
	c.Grants[alias] = g
	if err := c.Save(); err != nil {
		return fail(ExitConfig, "the copy exists but the mapping was not saved; rerun the same grant: %v", err)
	}
	fmt.Fprintf(e.Stdout, "granted %q: one concealed field copied to the agent vault\n", alias)
	return nil
}

// mapped loads an existing grant and opens the operator store.
func mapped(e *Env, in *invocation) (*config.Config, config.Grant, vault.Store, func(), error) {
	var g config.Grant
	alias, err := aliasArg(in)
	if err != nil {
		return nil, g, nil, nil, err
	}
	c, unlock, err := lockedConfig()
	if err != nil {
		return nil, g, nil, nil, err
	}
	g, ok := c.Grants[alias]
	if !ok {
		unlock()
		return nil, g, nil, nil, fail(ExitRefused, "%q is not a grant managed by this Mac; nothing changed", alias)
	}
	s, err := operator(context.Background(), e, c)
	if err != nil {
		unlock()
		return nil, g, nil, nil, err
	}
	return c, g, s, unlock, nil
}

func runRefresh(e *Env, in *invocation) error {
	c, g, s, unlock, err := mapped(e, in)
	if err != nil {
		return err
	}
	defer unlock()
	alias, ctx := in.args[0], context.Background()
	if g.State != config.Active {
		return fail(ExitConfig, "grant %q is incomplete; rerun the original grant command", alias)
	}
	if g.Vault != c.AgentVault {
		return fail(ExitRefused, "the grant does not point at the configured agent vault")
	}
	if err := requireAgentVault(ctx, s, c); err != nil {
		return err
	}
	it, ok, err := managed(ctx, s, g)
	if err != nil {
		return err
	}
	if !ok || it.Archived {
		return fail(ExitRefused, "the managed copy is missing or archived; run: op-handoff revoke %s, then grant again", alias)
	}
	value, err := sourceValue(ctx, s, g)
	if err != nil {
		return err
	}
	current, err := s.Get(ctx, g.Vault, g.Item)
	if err != nil {
		return fail(ExitRemote, "could not read the managed copy: %v", err)
	}
	for _, f := range current.Fields {
		if f.ID == vault.SecretFieldID && f.Value == value {
			fmt.Fprintf(e.Stdout, "%q is already current\n", alias)
			return nil
		}
	}
	if err := s.SetSecret(ctx, g.Vault, g.Item, value); err != nil {
		return fail(ExitRemote, "could not update the managed copy: %v", err)
	}
	fmt.Fprintf(e.Stdout, "refreshed %q\n", alias)
	return nil
}

func runRevoke(e *Env, in *invocation) error {
	c, g, s, unlock, err := mapped(e, in)
	if err != nil {
		return err
	}
	defer unlock()
	alias, ctx := in.args[0], context.Background()
	// A vault the operator cannot see must not look like an already-deleted item.
	if _, err := selectVault(ctx, s, g.Vault); err != nil {
		return err
	}
	it, ok, err := managed(ctx, s, g)
	if err != nil {
		return err
	}
	if ok {
		if err := s.Delete(ctx, g.Vault, it.ID); err != nil {
			return fail(ExitRemote, "could not delete the managed copy: %v", err)
		}
	}
	delete(c.Grants, alias)
	if err := c.Save(); err != nil {
		return fail(ExitConfig, "the copy was deleted but the mapping was not saved; rerun revoke: %v", err)
	}
	result := "deleted the managed copy"
	if !ok {
		result = "the managed copy was already gone; removed the mapping"
	}
	fmt.Fprintf(e.Stdout, "revoked %q: %s.\nThe credential itself is still valid: rotate or revoke it with its provider. 1Password may keep the deleted copy in Recently Deleted for 30 days.\n", alias, result)
	return nil
}
