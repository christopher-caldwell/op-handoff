# Authentication

| Commands | Sign-in | Who |
| --- | --- | --- |
| `with-file` | signing token from the Keychain | unattended |
| `with-env` | agent token from the Keychain | unattended |
| `check` | each enrolled token | unattended |
| `setup token` | the token being enrolled | person |
| `grant`, `refresh`, `revoke`, `setup agent-vault` | 1Password desktop app approval | person |
| `with-file --desktop` | 1Password desktop app approval | person |

- op-local does not read `OP_SERVICE_ACCOUNT_TOKEN`, other `OP_*` variables or `op` sessions.
- Tokens are stored as generic passwords under your macOS username, read and written with
  `/usr/bin/security`, and never passed as process arguments.
- Desktop approval is per process, so each operator command may prompt.
- `check` and `setup token` refuse a signing token that can see the agent vault, and an agent token that can
  see a signing vault. They cannot confirm a token is read-only: set that when you create the service account.
