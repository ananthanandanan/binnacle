# Releases

How a version of Binnacle is made. Only the maintainer tags a release.

## What a release is

Pushing a tag like `v0.1.0` runs `.github/workflows/release.yml`. It runs the tests, then
[GoReleaser](https://goreleaser.com) with `.goreleaser.yaml`, which:

- builds for macOS and Linux, on arm64 and amd64, as one static binary each;
- packs each into `binnacle_VERSION_OS_ARCH.tar.gz`, like `binnacle_0.1.0_darwin_arm64.tar.gz`;
- writes `checksums.txt`;
- writes a changelog from the commit messages since the last release;
- makes a GitHub Release with all of them;
- writes `Casks/binnacle.rb` to the [Homebrew tap](https://github.com/ananthanandanan/homebrew-tap),
  so `brew install ananthanandanan/tap/binnacle` gets the new version.

A tag with a suffix, like `v0.1.0-rc.1`, is a test: a pre-release, not shown as Latest, and the
tap is left alone. Test tags can stay. A release's changelog starts at the last release, not at
a test tag (the step "Find the previous release" in the workflow).

`go install github.com/ananthanandanan/binnacle@v0.1.0` works as soon as the tag is pushed.

## The Homebrew tap

The workflow writes to `ananthanandanan/homebrew-tap` with the repo secret `HOMEBREW_TAP_TOKEN`: a
fine-grained token with Contents read and write on that repo only. The cask clears the macOS
download mark after install (`xattr`), since the binaries are not signed by Apple.

When the token expires, the release still happens on GitHub, but the run fails at the tap and
Homebrew keeps the old version. Make a new token the same way and save it under the same name. The
next release updates the tap.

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

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org): a type, an
optional scope in brackets, a colon, then what the commit does. GoReleaser sorts commits by the
type:

| Group | Type | Example |
| --- | --- | --- |
| Added | `feat` | `feat: add a filter to :stacks` |
| Fixed | `fix` | `fix(amplify): a staging app's site shows under staging` |
| Docs | `docs` | `docs: explain the RDS secret link` |
| Build and CI | `ci`, `build` | `ci: run the macOS build weekly` |
| Other | `refactor`, `test`, `chore`, anything else | `chore: bump the AWS SDK` |

Commits from before v0.1.3 use plain verbs (`Add`, `Fix`); only new commits go into a changelog.
Commits about the mockups, the design doc, or next steps are notes for the maintainer and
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
   `.tar.gz` files, `checksums.txt`, and the changelog. The tap has a commit `binnacle vX.Y.Z`.
7. `brew upgrade binnacle` (or download one), then `binnacle --version`. It says
   `binnacle v0.1.0 (commit ..., DATE)`.
8. Edit the release notes if the changelog needs words.

## If a release goes wrong

Don't move a tag that people may have installed. Fix it in a new commit, and release the next
patch version, like `v0.1.1`. A release that was never announced can be deleted on GitHub, with
its tag, before the new one.
