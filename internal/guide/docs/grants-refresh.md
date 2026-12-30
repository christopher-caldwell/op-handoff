# Refresh a grant

Operator only. Run after you rotate the source field.

```sh
op-handoff refresh example-api
```

Only the managed item's `credential` field is updated. If the copy is already current, nothing is written.
If the copy is missing, archived or untagged, refresh refuses; see `op-handoff guide grants revoke`.
