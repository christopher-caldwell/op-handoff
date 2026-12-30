# Releasing

Nothing here runs automatically. Publish only after review.

1. Set `VERSION`, update the version in `README.md`, commit.
2. Run the tests, including the disposable keychain test:

   ```bash
   OP_LOCAL_KEYCHAIN_TEST=1 go test -count=1 ./...
   ```

3. Build and verify (needs a clean tree):

   ```bash
   scripts/package.sh 0.1.0
   ```

   This writes `dist/op-local_0.1.0_darwin_arm64.tar.gz` and its `.sha256`. Rebuilding the same commit with the
   same Go and Command Line Tools versions should give the same checksum.

4. Complete the live checks below.
5. After approval, create the repository and tag, then attach both files to a GitHub release:

   ```bash
   git tag v0.1.0
   git push origin main v0.1.0
   gh release create v0.1.0 dist/op-local_0.1.0_darwin_arm64.tar.gz dist/op-local_0.1.0_darwin_arm64.tar.gz.sha256 --draft --verify-tag
   ```

Do not sign with another app's signing identity. No signing or 1Password credential is needed to build.

## Acceptance before first use

Record the commit and archive SHA-256 for the exact binary under test. A packaged binary passes when these checks pass:

- [ ] The install instructions work in a clean user directory and stop on a checksum mismatch. The installed binary runs `version`, `guide --help`, and each indexed guide with `op` and language toolchains absent from `PATH`. Guides return versioned Markdown and JSON before setup.
- [ ] On the Mac that will run the release, import the two private signing lookups and enroll the existing Keychain item. With the 1Password desktop app locked or closed, `check` retrieves both Documents using the read-only service account. The Keychain item is already authorized for the release session.
- [ ] Sign disposable artifacts through the Smaller Talk and Jesinia signing entry points. Both signatures verify against the apps' tracked public keys. Smaller Talk also verifies the speech helper. A failed fetch stops signing, and temporary signing files are cleared after success and failure. This check runs the signing entry points only, without creating tags or publishing.
- [ ] In a disposable 1Password setup, grant a single field through desktop approval. Repeat the grant, refresh the same managed copy after a source change, and revoke it. Confirm that only the concealed `credential` field was copied and that the separate read-only agent token can use it through `with-env` before revoke. A fresh read after revoke fails. Check that each token can access only its designated vault.

Record fixture tests and live 1Password tests separately. Once both apps accept the integration on their release branches, use the next authorized releases to verify normal build gates, public downloads, and the updaters.

Before publishing the utility, confirm the destination repository and its license. This repository has no project license yet.
