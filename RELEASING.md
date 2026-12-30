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

## Before the first publication

Not covered by automated tests; each needs a real account and a person's approval:

- [ ] `setup token` against the existing "release signing" Keychain item, including the first access prompt,
      and again from the unattended session that will publish.
- [ ] `check`, then `with-file` for each signing alias; verify a signature made with the fetched key.
- [ ] Desktop approval: `setup agent-vault`, `grant`, `refresh`, `revoke` with a disposable item. Confirm the
      `op-local-grant-` tag survives, and that only the `credential` field was copied.
- [ ] `setup token --profile agent` with a separate read-only token, then `with-env`.
- [ ] Confirm the signing token cannot see the agent vault and neither token can write.
- [ ] Choose a license for this repository. None is included yet.
