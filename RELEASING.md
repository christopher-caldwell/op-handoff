# Releasing op-local

## Build host and CI

The supported build runs on an Apple Silicon Mac with Go 1.27.5 and the Xcode Command Line Tools. The 1Password SDK uses CGO to build the desktop integration. The package script targets macOS 13 and uses `codesign` and `otool` to verify the result. Build and run the macOS smoke tests locally. The package script needs neither 1Password credentials nor a Developer ID certificate.

A standard Ubuntu runner can check archive contents and checksums or upload assets already built and verified on the Mac. The current build requires the macOS SDK and Apple tools. Linux builds for this macOS target would need a Darwin C toolchain and independent verification on macOS. This route has yet to be tested. No GitHub Actions runner is needed for the local build and manual release below.

## Preflight for a public repo

- Confirm the GitHub owner and repository name, the project license, and the commit identities you intend to publish. This checkout contains a non `noreply` commit email and has no project license. If a license is added, include its required notices in the installed archive before issuing its final checksum.
- Review the source and the Git history for credentials, private vault and item IDs, personal account selectors, and local paths. Private lookups, Keychain tokens, test state, toolchains, and build caches belong outside the published tree. `dist/` is for release assets.
- Confirm `VERSION` and the [release notes](docs/releases/0.1.0.md). Complete the acceptance checks below and record the build commit and digest. Sign only disposable files for acceptance. The signing identities for the apps are specific to those apps.

## Build and verify on the local Mac

Run from the clean source checkout. The first command uses a disposable Keychain file.

```bash
OP_LOCAL_KEYCHAIN_TEST=1 go test -count=1 ./...
```

```bash
scripts/package.sh
```

The script runs Go vet and tests, builds the binary, creates a reproducible archive and its SHA-256 file under `dist/`, and smoke tests the extracted binary with an empty `PATH`. It uses `VERSION` when called without an argument. Keep both files together and record the source commit shown by the script. A rebuild uses the same Go and Command Line Tools versions for reproducible output.

## Publish the approved candidate

These steps apply once the source, license, and public destination are approved. Use the same shell for the commands below. Assign the approved `OWNER/REPO` and use the exact Git commit recorded by the build. If an annotated release tag already exists, inspect its commit and use it only if it matches the approved build.

```bash
repo='OWNER/REPO'
release_commit='APPROVED_BUILD_COMMIT'
version=$(cat VERSION)
tag="v$version"
asset="op-local_${version}_darwin_arm64.tar.gz"
```

If this is the first release and the approved repository has yet to be created:

```bash
gh repo create "$repo" --public --source=. --remote=origin
```

After checking `git remote get-url origin`, tag the approved build and push the exact default branch and tag together.

```bash
test "$(git rev-parse HEAD)" = "$release_commit" &&
  git tag -a "$tag" -m "op-local $version" &&
  git push --atomic origin HEAD:refs/heads/main "refs/tags/$tag"
```

Create a draft that requires the pushed tag and includes both assets.

```bash
gh release create "$tag" "dist/$asset" "dist/$asset.sha256" --repo "$repo" --draft --verify-tag --notes-file "docs/releases/$version.md"
```

Before publishing, read the draft details and compare the downloaded bytes to the verified package. Reuse an existing draft if its tag and assets match the candidate. Resolve conflicts before publishing.

```bash
gh release view "$tag" --repo "$repo" --json isDraft,tagName,assets,url
```

```bash
download=$(mktemp -d)
gh release download "$tag" --repo "$repo" --dir "$download" --pattern "$asset" --pattern "$asset.sha256" &&
  cmp "dist/$asset" "$download/$asset" &&
  cmp "dist/$asset.sha256" "$download/$asset.sha256" &&
  (cd "$download" && shasum -a 256 -c "$asset.sha256")
```

Publish after those comparisons pass.

```bash
gh release edit "$tag" --repo "$repo" --draft=false --latest --verify-tag
```

Confirm the released tag and asset names, then use a signed out browser or an anonymous download to check that both assets are public. Compare the downloaded bytes and run `scripts/verify.sh` against the downloaded archive on the Mac. Keep published assets and tags fixed. If a published binary needs a change, issue a new version. [GitHub release documentation](https://docs.github.com/en/repositories/releasing-projects-on-github/managing-releases-in-a-repository?tool=cli)

## Acceptance before first use

Record the commit and archive SHA-256 for the exact binary under test. A packaged binary passes when these checks pass:

- [ ] The install instructions work in a clean user directory and stop on a checksum mismatch. The installed binary runs `version`, `guide --help`, and each indexed guide with `op` and language toolchains absent from `PATH`. Guides return versioned Markdown and JSON before setup.
- [ ] On the Mac that will run the release, import the two private signing lookups and enroll the existing Keychain item. With the 1Password desktop app locked or closed, `check` retrieves both Documents using the read-only service account. The Keychain item is already authorized for the release session.
- [ ] Sign disposable artifacts through the Smaller Talk and Jesinia signing entry points. Both signatures verify against the apps' tracked public keys. Smaller Talk also verifies the speech helper. A failed fetch stops signing, and temporary signing files are cleared after success and failure. This check runs the signing entry points only, without creating tags or publishing.
- [ ] In a disposable 1Password setup, grant a single field through desktop approval. Repeat the grant, refresh the same managed copy after a source change, and revoke it. Confirm that only the concealed `credential` field was copied and that the separate read-only agent token can use it through `with-env` before revoke. A fresh read after revoke fails. Check that each token can access only its designated vault.

Record fixture tests and live 1Password tests separately. Once both apps accept the integration on their release branches, use the next authorized releases to verify normal build gates, public downloads, and the updaters.

### macOS arm64 0.1.0 acceptance record

Tested build `11a0e62` with archive SHA-256 `0582f766633261da44da856b88ece112e44f68e845c91fa39e28ec61c891265e`.

- Clean-home installation, checksum failure, and all 13 embedded guide pages passed without language runtimes or `op` on `PATH` when running the installed binary.
- The existing signing token retrieved both Documents through the SDK. Both apps' opt-in signing entry points signed disposable artifacts and verified against the tracked public keys, including Smaller Talk's speech helper. A missing alias stopped signing and the temporary key files were removed. The SDK path used the service account without a desktop approval prompt.
- Live desktop approval granted one concealed field into a disposable vault. A repeat reused the item, refresh updated that item, and the separate read-only agent token used the refreshed field. After revoke the still-valid agent token could no longer read the item. The test vault, source item, and local Keychain entry were deleted. The temporary account had a one-hour expiry and access only to the deleted vault.
- The opt-in integration changes were exercised in disposable checkouts. Application release publication, public downloads, and updater runs are covered by the next authorized releases after integration.
