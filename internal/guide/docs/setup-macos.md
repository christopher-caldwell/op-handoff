# Set up a Mac

You need an existing read-only service-account token for the signing vault. op-local does not create tokens.

## 1. Import existing lookups

A lookup is a private file with four lines: desktop account, vault ID, Document ID, Keychain item name.
It must have mode 0600.

```sh
op-local setup import smaller-talk --lookup ~/.config/smaller-talk/1password-signing-key
op-local setup import jesinia --lookup ~/.config/parakeet-local/1password-signing-key
```

Use your `$XDG_CONFIG_HOME` paths if set. If a lookup has no fourth line, add `--keychain-service <name>`.

## 2. Enroll the token

```sh
op-local setup token --profile signing
```

If the Keychain item from line 4 already exists, it is used unchanged. The first time, macOS may ask you to
allow `security` to read it; do this once from a desktop session before unattended use. If it does not exist,
you are prompted for the token without echo. A password manager can pipe it in with `--token-stdin`.
`--replace-token` overwrites an existing item.

## 3. Check

```sh
op-local check
```

## Operator and agent setup (only for API grants)

Create a custom vault for agents in 1Password, and a separate service account with read-only access to only
that vault. Then:

```sh
op-local setup account --account "Example Account"
op-local setup agent-vault --vault "Agent API"
op-local setup token --profile agent
```

The account is the name shown at the top of the 1Password app sidebar, or the account UUID. An imported
line 1 written for `op --account` (such as a sign-in address or shorthand) may not work: run `setup account`.
In the 1Password app, enable Settings > Developer > Integrate with other apps (SDK integration).

Lookups and config never belong in Git.
