# Limitations

- Not an isolation boundary. Any process running as you may be able to read the Keychain items (the `security`
  tool is allowed to), the config, the temporary file while a command runs, or a child's environment.
  An agent running as you can therefore reach the signing token. Use a separate macOS user or machine if that
  matters.
- Not an API policy proxy. A granted key can do whatever the provider allows it to do.
- The command you run receives the secret and can keep or leak it.
- If op-handoff is killed with SIGKILL, or the Mac loses power, the temporary directory is not removed. Delete
  leftover `op-handoff-*` directories in `$TMPDIR`. Deletion is not secure erasure.
- Grant mappings live on one Mac. Losing the config means removing managed items by hand in 1Password.
- Documents are limited by the SDK's message size (about 50 MB).
- macOS on Apple Silicon only.
- The binary is ad-hoc signed and not notarized.
