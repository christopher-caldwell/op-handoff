# Refresh a grant

Operator only. Run after you rotate the source field.

```sh
op-local refresh example-api
```

Only the managed item's `credential` field is updated. If the copy is already current, nothing is written.
If the copy is missing, archived or untagged, refresh refuses; see `op-local guide grants revoke`.
