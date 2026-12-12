# The docs, and when to change them

This folder is the docs site, published at <https://ananthanandanan.github.io/binnacle/> from
`main` (see `zensical.toml` and `.github/workflows/docs.yml`). This file is for people changing
Binnacle and is left out of the site.

**A doc that says something the app does not do is a bug.** Fix it in the commit that made it
wrong. The table says which change touches which doc.

| Doc | Covers | Change it when you change |
| --- | --- | --- |
| `index.md` | what Binnacle is and is not | what it promises: read only, secrets, costs, telemetry |
| `start/install.md` | ways to install | releases, `.goreleaser.yaml`, Homebrew, Go version in `go.mod` |
| `start/first-run.md` | profiles, logins, regions, what is read at start | `internal/awsprofile`, `internal/awsid`, `internal/awscfg`, the first screens |
| `start/tour.md` | ten steps through the demo | `internal/demo`, or any screen the tour shows |
| `screens/*.md` | one page per screen: captures, what everything means, calls, traps | that screen's file in `internal/ui`, its help, its AWS calls |
| `concepts/*.md` | how things work: sorting, database links, secrets, costs, read only, freshness | `internal/groups`, `internal/inventory/dblinks.go`, `internal/settings`, `internal/secrets`, `internal/cache`, billed calls |
| `guides/*.md` | task walks across screens | keys, screen flow, or what a screen shows |
| `reference/keys.md` | every key | **generated**: run `go run ./internal/docgen` after changing `helpFor`, `helpNotes`, or `docs.go` |
| `reference/glossary.md` | every mark, colour, and word | the marks table is **generated** from `internal/ui/marks.go`; the rest by hand when a word or colour changes |
| `reference/faq.md` | common questions | any behaviour an answer describes |
| `reference/flags.md` | flags, environment variables, start-up errors | `main.go`, `internal/awsprofile`, `internal/awscfg` |
| `config.md` | `.binnacle.yaml` | `internal/groups/config.go`, `internal/groups` |
| `permissions.md` | every AWS call, the IAM policy, costs | any AWS call: `permissions_test.go` fails until it is listed |
| `develop/*.md` | architecture, development, release | package layout, checks in `AGENTS.md`, release workflow |
| `assets/demo.gif` | the GIF at the top of the repo's README | the picker, Home's grid, Service, Logs, or Every environment: record it again with `assets/demo.tape` (the steps are at its top). Its background is `assets/demo-bg.svg`, rendered to `demo-bg.png` |
| `assets/logo.svg`, `logo.png`, `favicon.png`, `social-preview.*` | the logo, the site's icon, and GitHub's link preview | the logo: render the PNGs again from the SVGs (`social-preview.svg` says how) |
| `/badges/*.svg` on the site (not in `docs/`) | the README's badges | made by `.github/badges.py` in the Docs workflow, after each push, CI run, and release on main. Change the look or the list there |
| `design.md`, `mockups.html` | the design and roadmap (not on the site) | plans |

## Checks

- `go test ./...` fails when `reference/keys.md`, the glossary's marks, or a screen page's keys
  table is out of date (`internal/docgen`), when a help link names a page that does not exist, or
  when an AWS call is missing from `permissions.md`.
- The site must build with no warnings:
  `docker run --rm -v "$PWD":/docs zensical/zensical:0.1.6 build --clean --strict`. CI runs the
  same build on every push that touches `docs/`.
- Captures come from `binnacle --demo` only. No real account data, ever.
