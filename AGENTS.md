# Releases

When the maintainer asks to cut a release, start from a clean `main` on the release Mac and inspect the changes. Use `just release <version>` for a version the maintainer specifies or a larger bump warranted by the changes. Otherwise run `just release` for the next patch. Start with `v0.0.1` from the `0.0.0` development version.

Follow [RELEASING.md](RELEASING.md) for the initial public repository setup. Preparation uses `just release-prepare` and stops at local assets. The release recipe owns the version commit, build, tag, draft, upload, publication, and public download checks. Preserve the original `dist/` files and release checkpoint after an interruption, then rerun the same recipe. Resolve conflicting tags or assets before continuing.

Releases build on the local Apple Silicon Mac. A request for documentation, review, or preparation gives scope for those tasks. A request to cut a release authorizes the publication recipe.

Keep 1Password tokens, lookup files, and private account or vault selectors outside Git. Run `op-handoff guide` for the documentation matched to the installed binary.
