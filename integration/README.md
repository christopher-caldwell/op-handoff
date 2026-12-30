# Integration examples (for review; not applied)

Both patches are opt-in. With `OP_LOCAL_SIGNING_ALIAS` unset, release behavior is unchanged.
Signing identities, signature verification and local release gates are untouched.

| Patch | Base commit | Use |
| --- | --- | --- |
| `smaller-talk.patch` | 73533b2 | `OP_LOCAL_SIGNING_ALIAS=smaller-talk just release <version>` |
| `jesinia.patch` | 59bcee7 | `OP_LOCAL_SIGNING_ALIAS=jesinia bash scripts/sign_release.sh <version>` |

Apply with `git apply <patch>` in the project checkout after `op-local check` passes.
`op-local` must be on the release shell's `PATH`.

Differences to weigh before adopting:

- op-local replaces `fetch_release_key.sh` only on the opt-in path. It never falls back to desktop approval;
  for deliberate recovery unset the variable, or run `with-file --desktop` yourself.
- Smaller Talk signs with `minisign -W` (unencrypted key), which works unchanged.
- The GitHub Actions fallback is unaffected.
