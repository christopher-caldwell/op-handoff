package cli

import (
	"context"
	"errors"
	"slices"

	"op-local/internal/config"
	"op-local/internal/keychain"
	"op-local/internal/vault"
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
		return nil, fail(ExitConfig, "no %s token is enrolled; see: op-local guide setup macos", profile)
	}
	token, err := e.Tokens.Get(p.KeychainService)
	if errors.Is(err, keychain.ErrMissing) {
		return nil, fail(ExitAuth, "the %s token is not in the Keychain; run: op-local setup token --profile %s", profile, profile)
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
		return nil, fail(ExitConfig, "no desktop account is set; run: op-local setup account --account <name>")
	}
	s, err := e.Desktop(ctx, c.Account, e.Version)
	if err != nil {
		return nil, fail(ExitAuth, "1Password desktop sign-in failed: %v (see: op-local guide troubleshooting)", err)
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

// scopeProblem reports a token that can see vaults belonging to the other role.
func scopeProblem(c *config.Config, profile string, visible []vault.Vault) error {
	sees := func(id string) bool {
		return slices.ContainsFunc(visible, func(v vault.Vault) bool { return v.ID == id })
	}
	switch profile {
	case "signing":
		if c.AgentVault != "" && sees(c.AgentVault) {
			return fail(ExitRefused, "the signing token can access the agent vault; issue a signing token without it")
		}
		for _, d := range c.Documents {
			if !sees(d.Vault) {
				return fail(ExitAuth, "the signing token cannot access a configured document vault")
			}
		}
	case "agent":
		for _, d := range c.Documents {
			if sees(d.Vault) {
				return fail(ExitRefused, "the agent token can access a signing vault; issue a token limited to the agent vault")
			}
		}
		if c.AgentVault != "" && !sees(c.AgentVault) {
			return fail(ExitAuth, "the agent token cannot access the agent vault")
		}
	}
	return nil
}
