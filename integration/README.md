# Smaller Talk and Jesinia

The patches here show how each app can fetch its existing Minisign key through `op-handoff`. Apply them in the respective app repository once the utility is installed and `op-handoff check` confirms access to that app’s Document. Put `op-handoff` on the `PATH` used by the release process, including when it is started remotely.

| Patch | Base commit | Select the alias |
| --- | --- | --- |
| [Smaller Talk](smaller-talk.patch) | `73533b2` | `OP_HANDOFF_SIGNING_ALIAS=smaller-talk` |
| [Jesinia](jesinia.patch) | `59bcee7` | `OP_HANDOFF_SIGNING_ALIAS=jesinia` |

Run `git apply --check <patch>` from the app checkout before applying. Review the patch if the app has changed since its base commit. The alias selects the new retrieval path. Deliberate desktop recovery is documented in `op-handoff guide signing with-file`.

For acceptance, test each signing entry point with a disposable input and verify against the app’s tracked public key. Smaller Talk also verifies the speech helper. Keep the app’s existing build gates and publication steps for the next authorized release.

`OP_HANDOFF_SIGNING_ALIAS=smaller-talk just release <version>` is the publication entry point. `OP_HANDOFF_SIGNING_ALIAS=jesinia bash scripts/sign_release.sh <version>` signs a prepared DMG. Jesinia’s release runbook covers the steps before and after signing. Use disposable artifacts for acceptance and the full workflow for an authorized release.
