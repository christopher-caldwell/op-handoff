# Sign with a Document

```sh
op-handoff with-file smaller-talk -- minisign -S -s {file} -m app.dmg -x app.dmg.minisig
```

The Document is downloaded into a new owner-only directory (0700) and file (0600). `{file}` is replaced in
the arguments after the program name with its path; the command runs without a shell. The file is removed
when it finishes, and op-handoff returns its exit status. Messages from op-handoff go to stderr.

- `{file}` is required, and may be part of an argument: `--key={file}`.
- stdin, stdout and stderr are passed through, so a key passphrase prompt still works.
- `OP_*` variables are removed from the command's environment. The token is never passed to it.
- INT, TERM, HUP and QUIT are forwarded to the command and cleanup still runs.
- Verify the signature in your release script as before. op-handoff does not replace any release check.
- Retrying is safe: every run uses a new directory and changes nothing in 1Password.

## Deliberate desktop recovery

If the service account is unavailable and a person is present:

```sh
op-handoff with-file smaller-talk --desktop -- minisign -S -s {file} -m app.dmg
```

This is never used automatically.
