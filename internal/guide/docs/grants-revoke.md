# Revoke a grant

Operator only.

```sh
op-handoff revoke example-api
```

Deletes the managed copy in the agent vault and forgets the mapping. Only items recorded in this Mac's config
and still carrying their ownership tag are deleted.

Revoke does not invalidate the credential. Anything that already read it keeps it: rotate or revoke it with
the provider. 1Password may keep the deleted copy in Recently Deleted for 30 days.
