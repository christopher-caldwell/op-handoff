// Package keychain stores tokens in the macOS Keychain through /usr/bin/security.
//
// Using the system tool keeps the item's access list stable across op-handoff
// upgrades and compatible with items already read by existing release scripts.
// Tokens travel over pipes, never through process arguments.
package keychain

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"os/user"
	"regexp"
	"strings"
	"time"
)

const (
	securityTool = "/usr/bin/security"
	// maxToken keeps the "security -i" command within its line buffer.
	maxToken = 3500
)

type Keychain struct {
	// File selects a specific keychain file. Empty uses the default search list.
	File string
}

var (
	namePattern  = regexp.MustCompile(`^[A-Za-z0-9 ._@-]{1,128}$`)
	tokenPattern = regexp.MustCompile(`^ops_[A-Za-z0-9_\-=+/]+$`)
)

var ErrMissing = errors.New("Keychain item not found")

func ValidName(s string) bool  { return namePattern.MatchString(s) }
func ValidToken(s string) bool { return len(s) <= maxToken && tokenPattern.MatchString(s) }

func account(service string) (string, error) {
	u, err := user.Current()
	if err != nil || !namePattern.MatchString(u.Username) {
		return "", errors.New("cannot determine a usable macOS username")
	}
	if !ValidName(service) {
		return "", errors.New("Keychain item name may contain only letters, digits, spaces and . _ @ -")
	}
	return u.Username, nil
}

func (k Keychain) run(stdin string, args ...string) (string, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, securityTool, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", -1, errors.New("timed out waiting for Keychain access; unlock the Keychain or allow the security tool")
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", exit.ExitCode(), fmt.Errorf("Keychain access failed (security exit %d)", exit.ExitCode())
	}
	return out.String(), 0, err
}

func (k Keychain) find(service string, extra ...string) (string, error) {
	user, err := account(service)
	if err != nil {
		return "", err
	}
	args := append([]string{"find-generic-password", "-s", service, "-a", user}, extra...)
	if k.File != "" {
		args = append(args, k.File)
	}
	out, code, err := k.run("", args...)
	if code == 44 {
		return "", ErrMissing
	}
	return out, err
}

// Exists does not read the secret, so it never triggers an access prompt.
func (k Keychain) Exists(service string) (bool, error) {
	_, err := k.find(service)
	if errors.Is(err, ErrMissing) {
		return false, nil
	}
	return err == nil, err
}

func (k Keychain) Get(service string) (string, error) {
	out, err := k.find(service, "-w")
	if err != nil {
		return "", err
	}
	token := strings.TrimRight(out, "\n")
	if !ValidToken(token) {
		return "", errors.New("the Keychain item does not hold a service-account token")
	}
	return token, nil
}

// Set stores the token. It refuses to overwrite unless replace is true.
func (k Keychain) Set(service, token string, replace bool) error {
	user, err := account(service)
	if err != nil {
		return err
	}
	if !ValidToken(token) {
		return errors.New("that is not a service-account token")
	}
	update := ""
	if replace {
		update = "-U "
	}
	line := fmt.Sprintf("add-generic-password %s-s \"%s\" -a \"%s\" -w \"%s\"", update, service, user, token)
	if k.File != "" {
		if strings.ContainsAny(k.File, "\"\\\n") {
			return errors.New("unsupported keychain path")
		}
		line += fmt.Sprintf(" \"%s\"", k.File)
	}
	// "security -i" reads commands from stdin, keeping the token out of argv.
	if _, _, err := k.run(line+"\n", "-i"); err != nil {
		return errors.New("could not store the token in the Keychain")
	}
	// "security -i" can exit 0 after a failed command, so read the item back.
	stored, err := k.Get(service)
	if err != nil || stored != token {
		return errors.New("the token was not stored in the Keychain")
	}
	return nil
}
