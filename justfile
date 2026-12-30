default:
    @just --list

# Build and verify a candidate locally. Omit version to use VERSION.
release-prepare version="":
    scripts/release.sh prepare {{quote(version)}}

# Cut or resume a public release from main. Omit version for the next patch.
release version="":
    scripts/cut-release.sh {{quote(version)}}
