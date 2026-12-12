# Releases

How a version of Binnacle is made. Only the maintainer tags a release.

## What a release is

Pushing a tag like `v0.1.0` runs `.github/workflows/release.yml`. It runs the tests, then
[GoReleaser](https://goreleaser.com) with `.goreleaser.yaml`, which:

- builds for macOS and Linux, on arm64 and amd64, as one static binary each;
- packs each into `binnacle_VERSION_OS_ARCH.tar.gz`, like `binnacle_0.1.0_darwin_arm64.tar.gz`;
- writes `checksums.txt`;
- writes a changelog from the commit messages since the last tag;
- makes a GitHub Release with all of them.

A tag with a suffix, like `v0.1.0-rc.1`, makes a pre-release, not shown as Latest.

`go install github.com/ananthanandanan/binnacle@v0.1.0` works as soon as the tag is pushed.

## Versions

Tags look like `vMAJOR.MINOR.PATCH`, as in [Semantic Versioning](https://semver.org). Release
workflows run only for tags that start with `v`.

## The version a build says

Release builds set it with `-ldflags`:

```bash
go build -trimpath -ldflags "-s -w -X main.version=v0.1.0 -X main.commit=1a2b3c4 -X main.date=2026-12-11"
```

`date` is the commit's date, not the build's, so the same commit always builds the same binary.
Without `-X`, `--version` reads Go's build info (`version.go`). See
[Flags](../reference/flags.md#-version).

## The changelog

GoReleaser sorts commits by the first word of their message:

| Group | Messages that start with |
| --- | --- |
| Added | `Add`, `Show`, `Link`, `Guess`, `Pick`, `Say`, `Sort` |
| Fixed | `Fix` |
| Docs | `Docs`, `docs`, `docgen`, `README`, `Explain`, `Permissions page` |
| Build and CI | `CI:`, `Run the macOS` |
| Other | anything else |

So a commit message that says what it does, like `Add a filter to :stacks`, lands in the right
place. Commits about the mockups, the design doc, or next steps are notes for the maintainer and
are left out. Each line starts with the commit's short ID, which GitHub links.

## Checklist

1. `main` is green: CI and Docs.
2. The macOS run is green: Actions → macOS → Run workflow.
3. Try the build: `go build && ./binnacle --demo`, and every screen opens.
4. `goreleaser release --snapshot --clean` builds locally without publishing, if you have
   GoReleaser. CI runs `goreleaser check` on every push.
5. Tag and push:

    ```bash
    git tag -a v0.1.0 -m "v0.1.0"
    git push origin v0.1.0
    ```

6. Watch the Release run in the Actions tab. When it is done, check the Release page: four
   `.tar.gz` files, `checksums.txt`, and the changelog.
7. Download one and run `binnacle --version`. It says `binnacle v0.1.0 (commit ..., DATE)`.
8. Edit the release notes if the changelog needs words.

## If a release goes wrong

Don't move a tag that people may have installed. Fix it in a new commit, and release the next
patch version, like `v0.1.1`. A release that was never announced can be deleted on GitHub, with
its tag, before the new one.
