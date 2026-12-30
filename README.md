# op-local

A small macOS (Apple Silicon) CLI that uses 1Password Documents and single API fields without installing the
`op` CLI. It uses the official 1Password Go SDK.

## Install

```bash
shasum -a 256 -c op-local_0.1.0_darwin_arm64.tar.gz.sha256 &&
  tar -xzf op-local_0.1.0_darwin_arm64.tar.gz &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 0755 op-local_0.1.0_darwin_arm64/op-local "$HOME/.local/bin/op-local"
```

The binary is ad-hoc signed. If Gatekeeper blocks the first run, see [Apple's instructions for opening trusted software](https://support.apple.com/en-us/102445).

## Use

Documentation is built into the binary and works offline:

```sh
op-local guide
op-local guide setup macos
op-local guide agents quickstart
```

```sh
op-local setup import smaller-talk --lookup ~/.config/smaller-talk/1password-signing-key
op-local setup token --profile signing
op-local check
op-local with-file smaller-talk -- minisign -S -s {file} -m app.dmg
```

It is a convenience for retrieval and operator grants, not a same-user isolation boundary:
see `op-local guide reference limitations`.

## Develop

Needs Go 1.27.5 and the Xcode command line tools (CGO, for desktop app integration).

```bash
go vet ./... && go test ./...
OP_LOCAL_KEYCHAIN_TEST=1 go test ./internal/keychain
scripts/package.sh 0.1.0
```

`cmd/op-local-fixture` runs the CLI against a disposable fake 1Password for demonstrations and is not shipped.
Release steps: [RELEASING.md](RELEASING.md).
