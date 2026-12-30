package cli

import (
	"context"
	"errors"
	"slices"

	"github.com/christopher-caldwell/op-handoff/internal/config"
	"github.com/christopher-caldwell/op-handoff/internal/keychain"
	"github.com/christopher-caldwell/op-handoff/internal/vault"
)

func loadConfig() (*config.Config, error) {
	c, err := config.Load()
	return c, wrap(ExitConfig, err)
}

func lockedConfig() (*config.Config, func(), error) {
	unlock, err := config.Lock()
	if err != nil {
		return nil, nil, wrap(ExitConfig, err)
	}
	c, err := loadConfig()
	if err != nil {
		unlock()
		return nil, nil, err
	}
	return c, unlock, nil
}

// machine opens a store using only the named profile's Keychain token.
func machine(ctx context.Context, e *Env, p config.Profile, profile string) (vault.Store, error) {
	if p.KeychainService == "" {
		return nil, fail(ExitConfig, "no %s token is enrolled; see: op-handoff guide setup macos", profile)
	}
	token, err := e.Tokens.Get(p.KeychainService)
	if errors.Is(err, keychain.ErrMissing) {
		return nil, fail(ExitAuth, "the %s token is not in the Keychain; run: op-handoff setup token --profile %s", profile, profile)
	}
	if err != nil {
		return nil, wrap(ExitAuth, err)
	}
	s, err := e.ServiceAccount(ctx, token, e.Version)
	if err != nil {
		return nil, fail(ExitAuth, "service-account sign-in failed: %v", err)
	}
	return s, nil
}

// operator opens a store that the person approves in the 1Password app.
func operator(ctx context.Context, e *Env, c *config.Config) (vault.Store, error) {
	if c.Account == "" {
		return nil, fail(ExitConfig, "no desktop account is set; run: op-handoff setup account --account <name>")
	}
	s, err := e.Desktop(ctx, c.Account, e.Version)
	if err != nil {
		return nil, fail(ExitAuth, "1Password desktop sign-in failed: %v (see: op-handoff guide troubleshooting)", err)
	}
	return s, nil
}

// selectVault matches an ID first, then an exact, unambiguous name.
func selectVault(ctx context.Context, s vault.Store, sel string) (vault.Vault, error) {
	list, err := s.Vaults(ctx)
	if err != nil {
		return vault.Vault{}, wrap(ExitRemote, err)
	}
	if i := slices.IndexFunc(list, func(v vault.Vault) bool { return v.ID == sel }); i >= 0 {
		return list[i], nil
	}
	var found []vault.Vault
	for _, v := range list {
		if v.Title == sel {
			found = append(found, v)
		}
	}
	if len(found) != 1 {
		return vault.Vault{}, fail(ExitRemote, "%d vaults match that selector; use an exact unique name or an ID", len(found))
	}
	return found[0], nil
}

func selectItem(ctx context.Context, s vault.Store, vaultID, sel string) (string, error) {
	list, err := s.Items(ctx, vaultID)
	if err != nil {
		return "", wrap(ExitRemote, err)
	}
	var found []string
	for _, it := range list {
		if it.Archived {
			continue
		}
		if it.ID == sel {
			return it.ID, nil
		}
		if it.Title == sel {
			found = append(found, it.ID)
		}
	}
	if len(found) != 1 {
		return "", fail(ExitRemote, "%d items match that selector; use an exact unique title or an ID", len(found))
	}
	return found[0], nil
}

// scopeProblem checks the complete vault allowlist before enrolling a token.
func scopeProblem(c *config.Config, profile string, visible []vault.Vault) error {
	allowed := map[string]bool{}
	switch profile {
	case "signing":
		for _, d := range c.Documents {
			allowed[d.Vault] = true
		}
		if len(allowed) == 0 {
			return fail(ExitConfig, "import a signing Document lookup before enrolling its token")
		}
	case "agent":
		if c.AgentVault == "" {
			return fail(ExitConfig, "configure the destination vault with setup agent-vault before enrolling its token")
		}
		allowed[c.AgentVault] = true
	}
	for _, v := range visible {
		if !allowed[v.ID] {
			return fail(ExitRefused, "the %s token can access an unrelated vault; issue a token limited to the configured vaults", profile)
		}
		delete(allowed, v.ID)
	}
	if len(allowed) != 0 {
		return fail(ExitAuth, "the %s token cannot access a configured vault", profile)
	}
	return nil
}
