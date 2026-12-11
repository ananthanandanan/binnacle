# Binnacle: repo instructions

Binnacle is a read-only terminal app (TUI) for looking at an AWS account, written in Go and shipped
as one binary. Read [`docs/design.md`](docs/design.md) before planning any work. The screen
mockups are in [`docs/mockups.html`](docs/mockups.html).

Status: phases 1 and 2 are built (picker, Home, Service, Logs, Settings diff, Wiring check, and
the `:` palette with profile and region switching). Phase 3 is mostly built: Deploy watch (`w`,
ECS), and the `:stacks`, `:databases`, and `:secrets` lists. Phase 4 is built: Who changed what
(`:changes`, and `h` on the Service screen), and Risks and cost (`:risks`, `:cost`; cost is a paid
call, read only after a yes). Products and environments are built: `internal/groups` sorts
things by config, tags, name, then profile (production always wins), the top bar shows environment
badges, and `:groups` explains it; the config keys are in `docs/config.md`. The Service screen
shows its product's parts by environment (a column from 100 columns wide, else a line; `[` `]`
move through it and the right side follows, `enter` opens a row's list). Home opens on a product × environment grid when a profile holds more than one environment (`tab`
for the list). Logins, files, and websites (Cognito, S3, Amplify) show in the column and the grid,
found by name, tags, or the product's stacks. A database links to its services by plain settings,
its own RDS secret, the same stack, a stack export, or its secret's stack (`inventory.Wiring`);
`db?` marks a database address in a secret that nothing links. `guess: false` in the config
turns off the guess that plain names are production. Next: the release and docs work
(`docs/plan/release-and-docs.html`, kept out of git). The console link (`o`) is moved to "later" (see design.md, Phases).

## Rules

- **No company details, ever.** This repo is private now and will be published later, git history
  included. Never commit real account IDs, resource names, profile names, URLs, secret names, or
  configs from a real AWS setup. Use made-up examples only (the docs use Storefront, Helpdesk,
  Ledger, profile `acme-dev`, account `123456789012`).
- **Nothing hard-coded.** Profiles come from `~/.aws/config`, `--profile`, or `AWS_PROFILE`.
  Resources are discovered. Team setup goes in the optional `.binnacle.yaml`.
- **Read only.** No AWS call that creates, changes, or deletes anything. A new AWS call goes in
  `docs/permissions.md` (the policy, the screen table, and the cost table if billed); `permissions_test.go` fails until it does.
- **Never show secret values.** Not on screen, in logs, in exports, or in tests. Keep key names and
  short local fingerprints only. Only the Wiring check (`v` on the Settings diff or the Service
  screen) reads a secret's value, and only after the user says yes to the list of secrets it will read. It turns each value
  into fingerprints in memory and drops it at once (see `internal/secrets`).
- **Ask before calling AWS with a live profile**, even read-only. Say which profile and which calls.
- **Ask before installing tools** (Go, linters) on the machine.
- **Commit and push only when asked.** Never use `git add .`. Add files by name.

## Working with the owner

- Use short, plain English. The owner is learning AWS and wants to check every command before it
  runs, so show the command and say what it does.
- Use they/them for people.

## Stack

- Go, Bubble Tea, Lip Gloss, AWS SDK for Go v2.
- Build: `go build` gives one binary. Cross-builds for macOS (arm64, amd64) and Linux.
- Release builds: `go build -trimpath -ldflags "-s -w -X main.version=vX.Y.Z -X main.commit=SHA
  -X main.date=YYYY-MM-DD"`. Without `-X`, `--version` reads Go's build info (`version.go`).
- Releases: pushing a tag like `v0.1.0` runs `.github/workflows/release.yml`, which runs GoReleaser
  (`.goreleaser.yaml`): macOS and Linux, arm64 and amd64, `.tar.gz`, `checksums.txt`, changelog.
  A tag with a suffix (`v0.1.0-rc.1`) makes a pre-release. Tags are pushed only when the owner asks.
