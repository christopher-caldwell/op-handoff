# Install on macOS (Apple Silicon)

In the directory holding the two downloaded files:

```bash
shasum -a 256 -c op-local_{{version}}_darwin_arm64.tar.gz.sha256
mkdir -p ~/.local/bin
tar -xzf op-local_{{version}}_darwin_arm64.tar.gz
install -m 0755 op-local_{{version}}_darwin_arm64/op-local ~/.local/bin/op-local
~/.local/bin/op-local version
```

Add `~/.local/bin` to `PATH` if it is not there: `export PATH="$HOME/.local/bin:$PATH"` in `~/.zshrc`.

The checksum detects a damaged or mismatched download. It does not prove who published it, so download both
files from the official release page.

The binary is ad-hoc signed and not notarized. A browser download is quarantined and Gatekeeper will block it.
After verifying the checksum, you can remove the flag yourself:

```bash
xattr -d com.apple.quarantine ~/.local/bin/op-local
```

No `op` CLI, Go, Python or Homebrew is needed. `with-file` still needs whatever program you ask it to run
(for example `minisign`).
