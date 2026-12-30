# Use a granted field

```sh
op-handoff with-env example-api --env EXAMPLE_API_KEY -- ./deploy.sh
```

Reads the field with the **agent** token, sets one variable for the command and returns its exit status.
Nothing is written to disk and the value is not placed in arguments. The command, and its children, can read
and copy the value. Same-user processes may be able to see its environment.

`with-env` needs the mapping made by `grant`, so it works on the Mac where the grant was made (or one given a
copy of the private config and its own agent token).
