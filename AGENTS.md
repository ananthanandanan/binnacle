# Binnacle

Binnacle is a read-only terminal app (TUI) for looking at an AWS account, written in Go and shipped
as one binary. Read [`docs/design.md`](docs/design.md) before planning any work. The screen
mockups are in [`docs/mockups.html`](docs/mockups.html); every AWS call is in
[`docs/permissions.md`](docs/permissions.md); the config file is in
[`docs/config.md`](docs/config.md).

These rules apply to everyone who changes the code, human or AI agent.

## Non-negotiables

- **Read only.** No AWS call that creates, changes, or deletes anything. A new AWS call goes in
  `docs/permissions.md` (the policy, the screen table, and the cost table if billed);
  `permissions_test.go` fails until it does.
- **Never show secret values.** Not on screen, in logs, in exports, or in tests. Keep key names and
  short local fingerprints only. Only the Wiring check (`v` on the Settings diff, the Service
  screen, or the every-environment view) reads a secret's value, and only after the user says yes
  to the list of secrets it will read. It turns each value into fingerprints in memory and drops
  it at once (see `internal/secrets`).
- **Ask before a billed call.** A call that costs money runs only after the user says yes, with a
  note on what it costs. The one exception is listing S3 buckets in the background (about
  $0.000005 a call): it is stated in `docs/permissions.md` and `buckets: false` turns it off. New
  code must not add another.
- **No real account data in the repo.** The repo is public, git history included. Never commit real
  account IDs, resource names, profile names, URLs, secret names, or configs from a real AWS setup:
  not in code, tests, docs, screenshots, or commit messages. Use made-up examples only: the demo's
  Storefront, Helpdesk, Ledger, profiles like `acme-dev`, account `123456789012`.
- **Nothing hard-coded.** Profiles come from `~/.aws/config`, `--profile`, or `AWS_PROFILE`.
  Resources are discovered. Team setup goes in the optional `.binnacle.yaml`.
- **No telemetry.** Binnacle talks to AWS and nothing else, and writes nothing to disk.

## Where things are

- `main.go`, `version.go`: flags, wiring the AWS functions into the app, `--version`.
- `internal/ui`: every screen (Bubble Tea). Messages are handled in `app.go`'s `Update`; each
  screen has its own file and test file.
- `internal/inventory`: reading services, stacks, databases, logins, files, sites, and how they
  link (`dblinks.go`).
- `internal/groups`: products and environments, from config, tags, names, then profile.
- `internal/settings`, `internal/secrets`: the Settings diff and the Wiring check.
- `internal/logs`, `internal/changes`, `internal/risks`, `internal/cost`: their screens' AWS reads.
- `internal/demo`: the made-up data behind `--demo` and most UI tests.
- `docs/`: the user docs site (Zensical, `zensical.toml`, published to GitHub Pages by
  `.github/workflows/docs.yml`). `docs/README.md` says which change touches which doc.
  `docs/design.md` and `docs/mockups.html` are for developers and are left out of the site.
- `internal/docgen`: writes `docs/reference/keys.md` and the glossary's marks table from the
  help (`internal/ui/help.go`) and the legend (`internal/ui/marks.go`).

## Before you finish

- `gofmt -l .` prints nothing, `go vet ./...` is clean, `go test ./...` passes.
- A UI change has a test (see `internal/ui/*_test.go`: `press`, `checkFits` for 80×24), and you ran
  it in `go run . --demo`.
- A fix comes with a test that fails without it.
- Changed a key, a help note, or a mark? Run `go run ./internal/docgen`; a test fails until the
  docs match.
- Any doc your change makes wrong is fixed in the same commit. If you changed `docs/`, the site
  builds with no warnings: `docker run --rm -v "$PWD":/docs zensical/zensical:0.1.6 build --clean
  --strict` (or `pip install zensical==0.1.6`, then `zensical build --clean --strict`).
- Nothing from a real AWS account is in the diff.

## Working in this repo

- Never run the app against a live AWS profile without asking the person you work for, even
  though it only reads. Say which profile and which calls.
- Ask before installing tools.
- Commit and push only when asked. Add files by name, never `git add .`.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org):
  `feat:`, `fix:`, `docs:`, `ci:`, `build:`, `refactor:`, `test:`, or `chore:`, with an optional
  scope like `fix(amplify):`. The type picks the release changelog's group (`.goreleaser.yaml`),
  so a fix that is not `fix:` is missing from Fixed. One change per commit. The body says what was
  wrong and why the change fixes it.

## Stack and builds

- Go, Bubble Tea, Lip Gloss, AWS SDK for Go v2.
- Build: `go build` gives one binary. Cross-builds for macOS (arm64, amd64) and Linux.
- Release builds: `go build -trimpath -ldflags "-s -w -X main.version=vX.Y.Z -X main.commit=SHA
  -X main.date=YYYY-MM-DD"`. Without `-X`, `--version` reads Go's build info (`version.go`).
- Releases: pushing a tag like `v0.1.0` runs `.github/workflows/release.yml`, which runs GoReleaser
  (`.goreleaser.yaml`): macOS and Linux, arm64 and amd64, `.tar.gz`, `checksums.txt`, changelog.
  A tag with a suffix (`v0.1.0-rc.1`) makes a pre-release. Only the maintainer tags.

## What is built

Phases 1 to 4 of `docs/design.md`: picker, Home (list, and a product × environment grid when a
profile holds more than one environment), Service, Logs, Tasks, Deploy watch, Settings diff and
Wiring check, the `:` palette with profile and region switching, `:stacks`, `:databases`,
`:secrets`, Who changed what (`:changes`, `h`), Risks and cost (`:risks`, `:cost`). Products and
environments come from `internal/groups`; the Service screen shows its product's parts by
environment. A database links to its services by plain settings, its own RDS secret, the same
stack, a stack export, or its secret's stack (`inventory.Wiring`); `db?` marks a database address
in a secret that nothing links. The console link (`o`) is for later.
