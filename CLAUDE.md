# Binnacle: repo instructions

Binnacle is a read-only terminal app (TUI) for looking at an AWS account, written in Go and shipped
as one binary. Read [`docs/design.md`](docs/design.md) before planning any work. The screen
mockups are in [`docs/mockups.html`](docs/mockups.html).

Status: design only. No code yet.

## Rules

- **No company details, ever.** This repo is private now and will be published later, git history
  included. Never commit real account IDs, resource names, profile names, URLs, secret names, or
  configs from a real AWS setup. Use made-up examples only (the docs use Storefront, Helpdesk,
  Ledger, profile `acme-dev`, account `123456789012`).
- **Nothing hard-coded.** Profiles come from `~/.aws/config`, `--profile`, or `AWS_PROFILE`.
  Resources are discovered. Team setup goes in the optional `.binnacle.yaml`.
- **Read only.** No AWS call that creates, changes, or deletes anything.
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

## First step (not started)

1. Go module with Bubble Tea, Lip Gloss, and the AWS SDK.
2. Profile picker that lists the profiles in `~/.aws/config` (SSO included), plus `--profile` and
   `AWS_PROFILE`. Show profile, account, and region at the top.
3. README, Go `.gitignore`, MIT license.
