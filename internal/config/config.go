// Package config holds the private, versioned alias configuration. It contains
// selectors (vault and item IDs, account name, Keychain item names), never secrets.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

const Version = 1

type Config struct {
	Version    int                 `json:"version"`
	Account    string              `json:"operator_account,omitempty"`
	Signing    Profile             `json:"signing"`
	Agent      Profile             `json:"agent"`
	AgentVault string              `json:"agent_vault,omitempty"`
	Documents  map[string]Document `json:"documents"`
	Grants     map[string]Grant    `json:"grants"`
}

type Profile struct {
	KeychainService string `json:"keychain_service,omitempty"`
}

type Document struct {
	Vault string `json:"vault"`
	Item  string `json:"item"`
}

const (
	Pending = "pending"
	Active  = "active"
)

// Grant maps one source field to the one item op-handoff manages for it.
type Grant struct {
	State         string `json:"state"`
	SourceVault   string `json:"source_vault"`
	SourceItem    string `json:"source_item"`
	SourceSection string `json:"source_section,omitempty"`
	SourceField   string `json:"source_field"`
	Vault         string `json:"vault"`
	Item          string `json:"item,omitempty"`
	// Marker is a random tag stored on the managed item. It proves ownership.
	Marker string `json:"marker"`
}

var aliasPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func ValidAlias(a string) bool { return aliasPattern.MatchString(a) }

func Dir() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("cannot determine the home directory")
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "op-handoff"), nil
}

func Path() (string, error) {
	dir, err := Dir()
	return filepath.Join(dir, "config.json"), err
}

func empty() *Config {
	return &Config{Version: Version, Documents: map[string]Document{}, Grants: map[string]Grant{}}
}

// Load returns an empty config when none exists.
func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return empty(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot open %s", path)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s is readable by other users; run: chmod 600 on it", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s", path)
	}
	c := empty()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(c); err != nil {
		return nil, fmt.Errorf("%s is not a valid config file", path)
	}
	if c.Version != Version {
		return nil, fmt.Errorf("%s has config version %d; this binary supports %d", path, c.Version, Version)
	}
	if c.Documents == nil {
		c.Documents = map[string]Document{}
	}
	if c.Grants == nil {
		c.Grants = map[string]Grant{}
	}
	return c, c.Validate()
}

// Validate enforces the separation between signing material and the agent vault.
func (c *Config) Validate() error {
	if c.Signing.KeychainService != "" && c.Signing.KeychainService == c.Agent.KeychainService {
		return errors.New("signing and agent profiles must use different Keychain items")
	}
	if c.AgentVault == "" {
		return nil
	}
	for alias, d := range c.Documents {
		if d.Vault == c.AgentVault {
			return fmt.Errorf("document %q is in the agent vault; signing material must stay out of it", alias)
		}
	}
	return nil
}

// Save writes atomically with mode 0600.
func (c *Config) Save() error {
	if err := c.Validate(); err != nil {
		return err
	}
	dir, err := ensureDir()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return errors.New("cannot write the config directory")
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(append(data, '\n'))
	serr := tmp.Sync()
	cerr := tmp.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		return errors.New("cannot write the config file")
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "config.json"))
}

func ensureDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("cannot create %s", dir)
	}
	return dir, os.Chmod(dir, 0o700)
}

// Lock serializes commands that change the config. Call the result to unlock.
func Lock() (func(), error) {
	dir, err := ensureDir()
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, errors.New("cannot open the config lock")
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another op-handoff command is changing the config; retry when it finishes")
	}
	return func() { f.Close() }, nil
}
