# Authentication

| Commands | Sign-in | Who |
| --- | --- | --- |
| `with-file` | signing token from the Keychain | unattended |
| `with-env` | agent token from the Keychain | unattended |
| `check` | each enrolled token | unattended |
| `setup token` | the token being enrolled | person |
| `grant`, `refresh`, `revoke`, `setup agent-vault` | 1Password desktop app approval | person |
| `with-file --desktop` | 1Password desktop app approval | person |

- op-handoff does not read `OP_SERVICE_ACCOUNT_TOKEN`, other `OP_*` variables or `op` sessions.
- Tokens are stored as generic passwords under your macOS username, read and written with
  `/usr/bin/security`, and never passed as process arguments.
- Desktop approval is per process, so each operator command may prompt.
- `check` and `setup token` require the token to reach exactly its configured vaults. Select **Read Items**
  when you create the service account. The SDK reports which vaults it can access.
