package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"op-local/internal/config"
	"op-local/internal/keychain"
)

func aliasArg(in *invocation) (string, error) {
	if !config.ValidAlias(in.args[0]) {
		return "", fail(ExitUsage, "an alias uses lowercase letters, digits, dot, dash or underscore (max 64)")
	}
	return in.args[0], nil
}

// readLookup parses: account, vault ID, Document ID, Keychain item name.
func readLookup(path string) (lines [4]string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return lines, fail(ExitConfig, "cannot open the lookup file")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return lines, fail(ExitConfig, "the lookup is not a regular file")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return lines, fail(ExitRefused, "the lookup file is accessible to other users; set its mode to 0600")
	}
	sc := bufio.NewScanner(io.LimitReader(f, 4096))
	for i := 0; i < len(lines) && sc.Scan(); i++ {
		lines[i] = strings.TrimSpace(sc.Text())
	}
	if lines[1] == "" || lines[2] == "" {
		return lines, fail(ExitConfig, "the lookup file is incomplete (expected account, vault ID, Document ID, Keychain item)")
	}
	return lines, nil
}

func runImport(e *Env, in *invocation) error {
	alias, err := aliasArg(in)
	if err != nil {
		return err
	}
	if !in.has("lookup") {
		return fail(ExitUsage, "setup import needs --lookup <file>")
	}
	lines, err := readLookup(in.flags["lookup"])
	if err != nil {
		return err
	}
	service := lines[3]
	if in.has("keychain-service") {
		service = in.flags["keychain-service"]
	}
	if !keychain.ValidName(service) {
		return fail(ExitConfig, "a valid Keychain item name is required (lookup line 4 or --keychain-service)")
	}
	c, unlock, err := lockedConfig()
	if err != nil {
		return err
	}
	defer unlock()
	replace := in.has("replace")
	doc := config.Document{Vault: lines[1], Item: lines[2]}
	if old, ok := c.Documents[alias]; ok && old != doc && !replace {
		return fail(ExitRefused, "alias %q already points elsewhere; pass --replace to change it", alias)
	}
	if old := c.Signing.KeychainService; old != "" && old != service && !replace {
		return fail(ExitRefused, "this lookup names a different signing Keychain item; pass --replace to change it for all documents")
	}
	c.Documents[alias], c.Signing.KeychainService = doc, service
	if c.Account == "" {
		c.Account = lines[0]
	}
	if err := c.Save(); err != nil {
		return wrap(ExitConfig, err)
	}
	fmt.Fprintf(e.Stdout, "imported document alias %q\n", alias)
	return nil
}

func runToken(e *Env, in *invocation) error {
	profile := in.flags["profile"]
	if profile != "signing" && profile != "agent" {
		return fail(ExitUsage, "setup token needs --profile signing or --profile agent")
	}
	c, unlock, err := lockedConfig()
	if err != nil {
		return err
	}
	defer unlock()
	target, other := &c.Signing, &c.Agent
	if profile == "agent" {
		target, other = &c.Agent, &c.Signing
	}
	service := target.KeychainService
	if in.has("keychain-service") {
		service = in.flags["keychain-service"]
	}
	if service == "" {
		service = "op-local " + profile
	}
	if !keychain.ValidName(service) {
		return fail(ExitConfig, "a Keychain item name may contain only letters, digits, spaces and . _ @ -")
	}
	if service == other.KeychainService {
		return fail(ExitRefused, "signing and agent tokens must be in different Keychain items")
	}
	exists, err := e.Tokens.Exists(service)
	if err != nil {
		return wrap(ExitAuth, err)
	}
	replace := in.has("replace-token")
	store := !exists || replace
	var token string
	switch {
	case !store && in.has("token-stdin"):
		return fail(ExitRefused, "a Keychain item already exists; pass --replace-token to overwrite it")
	case !store:
		token, err = e.Tokens.Get(service)
	case in.has("token-stdin"):
		var data []byte
		data, err = io.ReadAll(io.LimitReader(e.Stdin, 8192))
		token = strings.TrimSpace(string(data))
	default:
		token, err = e.PromptToken()
	}
	if err != nil {
		return wrap(ExitAuth, err)
	}
	if !keychain.ValidToken(token) {
		return fail(ExitAuth, "that is not a 1Password service-account token")
	}
	if other.KeychainService != "" {
		// Reading the other token is only needed to reject reuse.
		if have, _ := e.Tokens.Exists(other.KeychainService); have {
			if t, err := e.Tokens.Get(other.KeychainService); err == nil && t == token {
				return fail(ExitRefused, "signing and agent roles need distinct service-account tokens")
			}
		}
	}
	if !in.has("no-verify") {
		ctx := context.Background()
		s, err := e.ServiceAccount(ctx, token, e.Version)
		if err != nil {
			return fail(ExitAuth, "1Password rejected the token: %v", err)
		}
		visible, err := s.Vaults(ctx)
		if err != nil {
			return wrap(ExitRemote, err)
		}
		if err := scopeProblem(c, profile, visible); err != nil {
			return err
		}
	}
	if store {
		if err := e.Tokens.Set(service, token, replace); err != nil {
			return wrap(ExitAuth, err)
		}
	}
	target.KeychainService = service
	if err := c.Save(); err != nil {
		return wrap(ExitConfig, err)
	}
	how := "stored in the Keychain"
	if !store {
		how = "using the existing Keychain item (unchanged)"
	}
	verified := "verified with 1Password"
	if in.has("no-verify") {
		verified = "NOT verified"
	}
	fmt.Fprintf(e.Stdout, "%s token enrolled: %s; %s\n", profile, how, verified)
	return nil
}

func runAccount(e *Env, in *invocation) error {
	account := strings.TrimSpace(in.flags["account"])
	if account == "" {
		return fail(ExitUsage, "setup account needs --account <name>")
	}
	c, unlock, err := lockedConfig()
	if err != nil {
		return err
	}
	defer unlock()
	c.Account = account
	if err := c.Save(); err != nil {
		return wrap(ExitConfig, err)
	}
	fmt.Fprintln(e.Stdout, "desktop account saved")
	return nil
}

func runAgentVault(e *Env, in *invocation) error {
	sel := in.flags["vault"]
	if sel == "" {
		return fail(ExitUsage, "setup agent-vault needs --vault <name-or-id>")
	}
	c, unlock, err := lockedConfig()
	if err != nil {
		return err
	}
	defer unlock()
	ctx := context.Background()
	s, err := operator(ctx, e, c)
	if err != nil {
		return err
	}
	v, err := selectVault(ctx, s, sel)
	if err != nil {
		return err
	}
	if !v.Custom {
		return fail(ExitRefused, "the agent vault must be a custom vault, not Private, Employee or Shared-with-everyone")
	}
	if c.AgentVault != "" && c.AgentVault != v.ID && len(c.Grants) > 0 {
		return fail(ExitRefused, "revoke existing grants before changing the agent vault")
	}
	if slices.ContainsFunc(mapValues(c.Documents), func(d config.Document) bool { return d.Vault == v.ID }) {
		return fail(ExitRefused, "that vault holds signing documents")
	}
	c.AgentVault = v.ID
	if err := c.Save(); err != nil {
		return wrap(ExitConfig, err)
	}
	fmt.Fprintln(e.Stdout, "agent vault saved")
	return nil
}

func mapValues[K comparable, V any](m map[K]V) (out []V) {
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
