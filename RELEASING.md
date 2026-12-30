# Releasing op-handoff

## Build host

Build on your Apple Silicon Mac with Go 1.27.5 and the Xcode Command Line Tools. The SDK uses CGO for desktop integration, and the archive is verified with `codesign` and `otool`. Packaging needs no 1Password token or Developer ID certificate. The release ships a macOS arm64 archive and its SHA-256 file.

Run releases with `just` on your Mac. GitHub hosts the repository and its release assets.

## Before the first public push

- Confirm the GitHub owner, repository name, project license, and commit identities you intend to publish. Review any commit email addresses. Put the approved project terms in `LICENSE` so the package can include them.
- Review tracked files and history for credentials, vault and item IDs, account selectors, and private paths. Keep Keychain tokens, private lookups, test state, toolchains, and build caches outside the public tree. The assets in `dist/` are uploaded separately.
- `0.0.0` is the development version. The first public candidate is `v0.0.1`. Its notes are in [docs/releases/0.0.1.md](docs/releases/0.0.1.md). Record acceptance for the exact binary you plan to publish.

## Prepare on your Mac

From the clean repository root:

```bash
just release-prepare
```

This runs the Go checks, builds and verifies the archive, and saves the tested commit and two asset hashes in a preparation receipt under `dist/`. Pass a version to preview it without changing `VERSION` or touching GitHub.

```bash
just release-prepare 0.0.1
```

The publication recipe prepares again if the version commit differs from the preview commit. Retain the receipt, archive, and checksum until publication is verified.

The native token storage test uses a disposable Keychain file. Run it from the Mac when reviewing changes to token enrollment.

```bash
OP_HANDOFF_KEYCHAIN_TEST=1 go test -count=1 ./internal/keychain
```

## Publish the prepared files

The first release needs a public GitHub `origin`, the approved license, and a reviewed commit on `origin/main`. On the Mac, start from a clean `main`. When the maintainer says to cut a release, run:

```bash
just release
```

The recipe chooses the next patch. Review the changes and pass an explicit version when they warrant a larger bump or the maintainer specifies one.

```bash
just release 0.0.1
```

The recipe commits the version bump, generates basic release notes when needed, builds and verifies the archive locally, and pushes the tested version commit. It checks the tag, uploads to a draft, verifies what GitHub received, publishes, and checks the public downloads. The command prints the chosen version and release URL.

For a retry, leave the original archive, receipt, and `dist/.release-in-progress` in place. Rerun `just release` from the same release commit. The recipe resumes the pending version and checks any existing assets against the prepared files. Once the public assets are verified, the checkpoint is cleared. A process killed before cleanup can leave `dist/.cut-release-lock`. Check that no release process is running before clearing that directory. Resolve a conflicting tag or asset before retrying. [GitHub release documentation](https://docs.github.com/en/repositories/releasing-projects-on-github/managing-releases-in-a-repository?tool=cli)

## Acceptance before first use

Record the commit and archive SHA-256 for the exact binary under test. A packaged binary passes when these checks pass:

- [ ] The install instructions work in a clean user directory and stop on a checksum mismatch. The installed binary runs `version`, `guide --help`, and each indexed guide with `op` and language toolchains absent from `PATH`. Guides return versioned Markdown and JSON before setup.
- [ ] On the Mac that will run the release, import the two private signing lookups and enroll the existing Keychain item. With the 1Password desktop app locked or closed, `check` retrieves both Documents using the read-only service account. The Keychain item is already authorized for the release session.
- [ ] Sign disposable artifacts through the Smaller Talk and Jesinia signing entry points. Both signatures verify against the apps' tracked public keys. Smaller Talk also verifies the speech helper. A failed fetch stops signing, and temporary signing files are cleared after success and failure. This check runs the signing entry points only, without creating tags or publishing.
- [ ] In a disposable 1Password setup, grant a single field through desktop approval. Repeat the grant, refresh the same managed copy after a source change, and revoke it. Confirm that only the concealed `credential` field was copied and that the separate read-only agent token can use it through `with-env` before revoke. A fresh read after revoke fails. Check that each token can access only its designated vault.

Record fixture tests and live 1Password tests separately. Once both apps accept the integration on their release branches, use the next authorized releases to verify normal build gates, public downloads, and the updaters.

### Acceptance for the unpublished op-local 0.1.0 preview

Tested build `11a0e62` with archive SHA-256 `0582f766633261da44da856b88ece112e44f68e845c91fa39e28ec61c891265e`.

- Clean-home installation, checksum failure, and all 13 embedded guide pages passed without language runtimes or `op` on `PATH` when running the installed binary.
- The existing signing token retrieved both Documents through the SDK. Both apps' opt-in signing entry points signed disposable artifacts and verified against the tracked public keys, including Smaller Talk's speech helper. A missing alias stopped signing and the temporary key files were removed. The SDK path used the service account without a desktop approval prompt.
- Live desktop approval granted one concealed field into a disposable vault. A repeat reused the item, refresh updated that item, and the separate read-only agent token used the refreshed field. After revoke the still-valid agent token could no longer read the item. The test vault, source item, and local Keychain entry were deleted. The temporary account had a one-hour expiry and access only to the deleted vault.
- The opt-in integration changes were exercised in disposable checkouts. Application release publication, public downloads, and updater runs are covered by the next authorized releases after integration.
