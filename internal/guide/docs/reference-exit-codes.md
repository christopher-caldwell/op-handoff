# Exit codes

| Code | Meaning |
| --- | --- |
| 0 | success |
| 1 | unexpected local failure |
| 2 | wrong usage or unknown guide topic |
| 3 | missing or invalid configuration |
| 4 | token, Keychain or sign-in problem |
| 5 | 1Password request failed or selector did not match exactly once |
| 6 | refused for safety |
| 126 | the child command could not be executed |
| 127 | the child command was not found |
| 128+n | interrupted by, or child ended by, signal n |

`with-file` and `with-env` pass the child's status through, so a child may return any of these.
op-handoff's own errors start with `op-handoff:` on stderr. `check` returns the code of its first failure.
