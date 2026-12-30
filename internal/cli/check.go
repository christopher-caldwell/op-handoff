package cli

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/christopher-caldwell/op-handoff/internal/config"
	"github.com/christopher-caldwell/op-handoff/internal/vault"
)

func runCheck(e *Env, in *invocation) error {
	if in.has("self-test") {
		return selfTest(e)
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	ctx := context.Background()
	offline := in.has("offline")
	var first error
	report := func(name string, err error, ok string) {
		if err != nil {
			fmt.Fprintf(e.Stdout, "FAIL  %s: %v\n", name, err)
			if first == nil {
				first = err
			}
			return
		}
		fmt.Fprintf(e.Stdout, "ok    %s: %s\n", name, ok)
	}
	fmt.Fprintf(e.Stdout, "op-handoff %s, config version %d\n", e.Version, c.Version)
	if len(c.Documents) == 0 && len(c.Grants) == 0 && c.Signing.KeychainService == "" && c.Agent.KeychainService == "" {
		return fail(ExitConfig, "nothing is configured on this Mac; see: op-handoff guide setup macos")
	}

	for _, p := range []struct {
		name    string
		profile config.Profile
	}{{"signing", c.Signing}, {"agent", c.Agent}} {
		if p.profile.KeychainService == "" {
			if p.name == "agent" && c.AgentVault != "" {
				report("agent token", fail(ExitAuth, "not enrolled; run: op-handoff setup token --profile agent"), "")
				continue
			}
			fmt.Fprintf(e.Stdout, "--    %s token: not configured\n", p.name)
			continue
		}
		exists, err := e.Tokens.Exists(p.profile.KeychainService)
		if err == nil && !exists {
			err = fail(ExitAuth, "not in the Keychain")
		}
		report(p.name+" token", wrap(ExitAuth, err), "present in the Keychain")
		if err != nil || offline {
			continue
		}
		s, err := machine(ctx, e, p.profile, p.name)
		if err == nil {
			visible, verr := s.Vaults(ctx)
			if err = wrap(ExitRemote, verr); err == nil {
				err = scopeProblem(c, p.name, visible)
			}
		}
		report(p.name+" access", err, "sign-in works and vault separation holds")
		if err != nil {
			continue
		}
		if p.name == "signing" {
			for _, alias := range slices.Sorted(maps.Keys(c.Documents)) {
				d := c.Documents[alias]
				_, data, err := s.ReadDocument(ctx, d.Vault, d.Item)
				if err == nil && len(data) == 0 {
					err = fail(ExitRemote, "the Document is empty")
				}
				clear(data)
				report("document "+alias, wrap(ExitRemote, err), "readable")
			}
		} else {
			for _, alias := range slices.Sorted(maps.Keys(c.Grants)) {
				g := c.Grants[alias]
				if g.State != config.Active {
					report("grant "+alias, fail(ExitConfig, "incomplete; rerun the grant"), "")
					continue
				}
				_, err := s.Get(ctx, g.Vault, g.Item)
				report("grant "+alias, wrap(ExitRemote, err), "readable")
			}
		}
	}
	if offline {
		for _, alias := range slices.Sorted(maps.Keys(c.Documents)) {
			fmt.Fprintf(e.Stdout, "--    document %s: configured, not checked (offline)\n", alias)
		}
		for _, alias := range slices.Sorted(maps.Keys(c.Grants)) {
			fmt.Fprintf(e.Stdout, "--    grant %s: %s, not checked (offline)\n", alias, c.Grants[alias].State)
		}
	}
	if first != nil {
		return wrap(ExitFailure, first)
	}
	return nil
}

// selfTest proves the embedded SDK core loads. It needs no network,
// credentials or 1Password, and does not prove that authentication works.
func selfTest(e *Env) error {
	if err := vault.CheckEmbeddedCore(context.Background(), e.Version); err != nil {
		return wrap(ExitFailure, err)
	}
	fmt.Fprintln(e.Stdout, "ok    embedded SDK core loaded and rejected a malformed token")
	state := "not found (needed only for operator commands and --desktop)"
	if e.DesktopLibrary() {
		state = "present (approval not tested)"
	}
	fmt.Fprintf(e.Stdout, "--    1Password desktop SDK library: %s\n", state)
	return nil
}
