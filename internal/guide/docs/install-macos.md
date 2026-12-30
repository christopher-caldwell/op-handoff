# Install on macOS (Apple Silicon)

In the directory holding the two downloaded files, verify and install the archive.

```bash
shasum -a 256 -c op-handoff_{{version}}_darwin_arm64.tar.gz.sha256 &&
  tar -xzf op-handoff_{{version}}_darwin_arm64.tar.gz &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 0755 op-handoff_{{version}}_darwin_arm64/op-handoff "$HOME/.local/bin/op-handoff" &&
  "$HOME/.local/bin/op-handoff" version
```

Add `~/.local/bin` to `PATH` if it is not there: `export PATH="$HOME/.local/bin:$PATH"` in `~/.zshrc`.

The checksum detects a damaged or mismatched download. It does not prove who published it, so download both
files from the official release page.

The binary is ad-hoc signed. If Gatekeeper blocks the first run, verify the publisher and download first,
then follow [Apple's instructions for opening trusted software](https://support.apple.com/en-us/102445).

No `op` CLI, Go, Python or Homebrew is needed. `with-file` still needs whatever program you ask it to run
(for example `minisign`).
