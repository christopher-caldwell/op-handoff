# Grant an API field

Operator only. Copies one concealed or text field into the agent vault as a concealed `credential` field of a
new API Credential item.

```sh
op-handoff grant example-api --from-vault "Work" --from-item "Example Service" --field "api key"
```

Selectors are exact names or IDs. Add `--section <name>` if two fields share a title.

Not copied: other fields, URLs, notes, attachments. Login password, username and notes fields are refused;
put the API credential in its own field. Sources in a signing vault are refused.

The managed item is titled `op-handoff: <alias>` and carries a random `op-handoff-grant-...` tag. Keep the tag:
without it op-handoff will not touch the item.

Repeating the same grant changes nothing. If a run is interrupted, run the same command again: the pending
item is found by its tag and reused. A different source for an existing alias is refused; revoke first.
