// Command op-handoff is the distributed binary.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/term"

	"github.com/christopher-caldwell/op-handoff/internal/cli"
	"github.com/christopher-caldwell/op-handoff/internal/keychain"
	"github.com/christopher-caldwell/op-handoff/internal/vault"
)

var version = "dev"

func main() {
	os.Exit(cli.Run(&cli.Env{
		Version: version,
		Stdin:   os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Tokens:         keychain.Keychain{},
		ServiceAccount: vault.NewServiceAccount,
		Desktop:        vault.NewDesktop,
		PromptToken:    promptToken,
		DesktopLibrary: desktopLibrary,
	}, os.Args[1:]))
}

func promptToken() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("no terminal for a hidden prompt; use --token-stdin")
	}
	fmt.Fprint(os.Stderr, "Service-account token (hidden): ")
	data, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return string(data), err
}

func desktopLibrary() bool {
	const lib = "Applications/1Password.app/Contents/Frameworks/libop_sdk_ipc_client.dylib"
	home, _ := os.UserHomeDir()
	for _, p := range []string{"/" + lib, filepath.Join(home, lib)} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}
