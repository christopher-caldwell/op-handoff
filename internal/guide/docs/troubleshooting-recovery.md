# Recovery

| Symptom | Fix |
| --- | --- |
| `no signing token is enrolled` | `op-handoff setup token --profile signing` |
| token `not in the Keychain` | same; check you are the same macOS user |
| Keychain timeout or access failure (common over SSH) | unlock the login keychain and allow `security` from a desktop session |
| `rejected the token` / sign-in failed | the token may be expired or revoked; enroll a new one with `--replace-token` |
| `could not read document` | run `op-handoff check`; moving a Document to another vault changes its ID, so re-import with `--replace` |
| desktop sign-in failed | open and unlock 1Password, enable Settings > Developer > Integrate with other apps, check `setup account` |
| `another op-handoff command is changing the config` | wait for it, then retry |
| grant interrupted | rerun the same `grant` command |
| copy missing or untagged | `op-handoff revoke <alias>`; for an untagged item, restore the tag or delete it by hand first |
| rate limit | wait; do not loop |

`op-handoff check --self-test` confirms the embedded 1Password core loads, with no network or credentials.
It does not test sign-in.
