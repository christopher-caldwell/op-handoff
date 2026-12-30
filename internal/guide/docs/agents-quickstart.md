# Quickstart for agents (op-handoff {{version}})

This tool reads 1Password Documents and single API fields without the `op` CLI.

## You may run these unattended

```sh
op-handoff version
op-handoff guide --format json
op-handoff check --offline
op-handoff check
op-handoff with-file smaller-talk -- minisign -S -s {file} -m app.dmg
op-handoff with-env example-api --env EXAMPLE_API_KEY -- ./deploy.sh
```

`smaller-talk` and `example-api` are aliases. `check --offline` lists the ones configured on this Mac.
`with-file` signs or publishes only if your command does: run release commands only when you were asked to release.

## A person must do these

`grant`, `refresh`, `revoke`, `setup agent-vault` and `--desktop` open a 1Password approval prompt.
`setup token` needs a token the person already has. Do not run them unless the person asked and is present.

## Rules

- Do not read token values from the Keychain or config, and do not print the temporary file or variable.
- Do not put vault IDs, item IDs or account names in repositories. Use aliases.
- Never ask a person to paste a token into a chat or a command argument.
- On failure, read the exit code (`op-handoff guide reference exit-codes`) before retrying.
- This tool is not a sandbox: see `op-handoff guide reference limitations`.
