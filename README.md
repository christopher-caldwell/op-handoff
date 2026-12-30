# op-handoff

Fetch a signing key from 1Password when a release needs it, or give an agent access to one API credential. `op-handoff` is an independent macOS CLI that uses the 1Password Go SDK and stores its service account tokens in macOS Keychain.

## Install

The release archive targets Apple Silicon and macOS 13 or later. Download the archive and its `.sha256` file from the same [GitHub release](https://github.com/christopher-caldwell/op-handoff/releases). The installed CLI runs without `op`, Go, Python, or Homebrew.

```bash
shasum -a 256 -c op-handoff_0.0.1_darwin_arm64.tar.gz.sha256 &&
  tar -xzf op-handoff_0.0.1_darwin_arm64.tar.gz &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 0755 op-handoff_0.0.1_darwin_arm64/op-handoff "$HOME/.local/bin/op-handoff" &&
  "$HOME/.local/bin/op-handoff" version
```

Put `~/.local/bin` on the `PATH` used by the terminal or agent that runs the command. The binary uses an ad hoc signature. If Gatekeeper blocks the first run, verify the publisher and download before following [Apple’s instructions for opening trusted software](https://support.apple.com/en-us/102445).

## Find the right command

The guide lives inside the binary and matches its version. You can read it before adding any configuration or connecting to 1Password.

```sh
op-handoff guide
op-handoff guide agents quickstart
op-handoff guide --format json
op-handoff check --offline
```

`guide` lists the pages and `guide <topic> <subtopic>` opens one. The JSON index includes the exact commands agents can use. `check --offline` lists the aliases configured on this Mac without contacting 1Password.

## Set up signing on a Mac

In 1Password, keep the existing signing Documents in a dedicated custom vault. Create a service account with **Read Items** access only to that vault. On another Mac, use the existing vault and token. Install the CLI, transfer the private Document lookups, and enroll the token in that Mac’s Keychain. The signing keys stay in 1Password between runs.

```sh
op-handoff guide setup macos
op-handoff setup import smaller-talk --lookup ~/.config/smaller-talk/1password-signing-key
op-handoff setup token --profile signing
op-handoff check
```

For Jesinia, use the alias `jesinia` and the lookup `~/.config/parakeet-local/1password-signing-key`. Use your private paths under `$XDG_CONFIG_HOME` if you set it. Keep lookup files and the tool’s config outside Git with permissions `0600`. Put each Mac’s token in Keychain using the hidden prompt or its existing Keychain item.

```sh
op-handoff with-file smaller-talk -- minisign -S -W -s '{file}' -m app.dmg
```

`with-file` substitutes the path of a temporary owner only file, runs the signer, and removes the file afterward. The signer can read the file during that run. The operator guide covers desktop recovery. The [Smaller Talk and Jesinia integration notes](integration/README.md) show where to call the utility and which commands publish.

## Grant one API field

Use a different custom vault and read only service account for agent API credentials. For operator commands, enable **Settings → Developer → Integrate with 1Password SDKs** in the 1Password desktop app. Set the desktop account, agent vault, and agent token using `op-handoff guide setup macos`.

```sh
op-handoff grant example-api --from-vault "Work" --from-item "Example Service" --field "api key"
op-handoff with-env example-api --env EXAMPLE_API_KEY -- ./trusted-command
op-handoff refresh example-api
op-handoff revoke example-api
```

`grant` copies a single field. `refresh` updates the same copy after rotation. `revoke` removes the managed copy from the vault. If a credential has already been retrieved, revoke or rotate it at the provider to end its use. `with-env` passes the value to the child process. Use it with programs you trust.

Vault separation limits each token’s access in 1Password. Processes running under the same macOS user can also reach credentials that user can read. See `op-handoff guide reference limitations` for the trust boundary.

## Develop and release

Build locally on an Apple Silicon Mac with Go 1.27.5 and the Xcode Command Line Tools. Run `just release-prepare` to build and check the current version. An authorized `just release` cuts or resumes the public release. The [release runbook](RELEASING.md) covers the acceptance checks and how to publish the prepared files to GitHub. The archive contains the binary, installation instructions, and license notices.

## License

[MIT](LICENSE)
