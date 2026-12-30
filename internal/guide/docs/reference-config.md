# Configuration

File: `${XDG_CONFIG_HOME:-~/.config}/op-handoff/config.json`, mode 0600. It holds names and IDs, never secrets.
Do not commit it. Commands write it; editing by hand is rarely needed.

```json
{
  "version": 1,
  "operator_account": "Example Account",
  "signing": { "keychain_service": "Local Release Signing" },
  "agent": { "keychain_service": "op-handoff agent" },
  "agent_vault": "<vault id>",
  "documents": { "smaller-talk": { "vault": "<vault id>", "item": "<item id>" } },
  "grants": {}
}
```

Temporary files are created under `$TMPDIR` as `op-handoff-*`.

If you used the unpublished `op-local` preview, rename its config directory to `op-handoff` before running setup. If the destination already exists, review both configurations before moving anything. The existing Keychain item names and grant ownership tags carry over with `config.json`.
