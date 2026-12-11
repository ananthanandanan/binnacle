# Development

How to build Binnacle, change it, and check your change. The rules for pull requests are in
`CONTRIBUTING.md`, and the rules for every change, by people or AI agents, are in `AGENTS.md`.

## Build and run

You need [Go](https://go.dev/dl/) 1.27 or newer. Nothing else.

```bash
git clone https://github.com/ananthanandanan/binnacle.git
cd binnacle
go build          # makes ./binnacle
./binnacle --demo # made-up data, no AWS calls
```

Work in `--demo` almost all the time. It has five profiles, `acme-dev`, `acme-staging`,
`acme-prod`, `acme-sandbox`, and `acme-main`, with three made-up products: Storefront, Helpdesk,
and Ledger. `acme-main` holds every environment in one account, so it shows the grid.
`acme-sandbox` has an expired login, to show the fix-it screen. `ledger-api` in `acme-dev` is a
failed service, with stopped tasks to look at.

!!! warning "Never commit anything from a real account"

    The repo is public, history included. No real account IDs, resource names, profile names,
    URLs, secret names, or configs: not in code, tests, docs, screenshots, or commit messages.
    Use the demo's names and account `123456789012`.

Run against a real profile only on your own account, and only with read-only permissions.

## Check your change

```bash
gofmt -l .      # prints nothing
go vet ./...    # no complaints
go test ./...   # passes
```

CI runs the same three, builds for Linux and both Macs, and checks the release config.

## Tests

Most UI tests drive the real app on demo data, key by key. The helpers are in
`internal/ui/*_test.go`:

| Helper | Does |
| --- | --- |
| `demoService(t, profile, name)` | the app on the Service screen of a demo service |
| `demoHome(t, profile)` | the app on Home of a demo profile |
| `press(t, a, keys...)` | presses keys, runs what they start, and returns the app |
| `runes("v")`, `enter`, `esc`, `tab` | keys to press |
| `typePalette(t, a, "stacks")` | opens `:`, types, and presses `enter` |
| `checkFits(t, name, view)` | fails if a screen is taller than 24 lines or wider than 80 columns |
| `flat(view)` | the screen as one line of plain text, to search in |

A test for a new screen or key looks like this:

```go
func TestTasksKey(t *testing.T) {
	a := demoService(t, "acme-dev", "ledger-api")
	a, _ = press(t, a, runes("t"))
	if a.screen != screenTasks {
		t.Fatalf("t should open Tasks, got %v", a.screen)
	}
	checkFits(t, "Tasks", a.View().Content)
}
```

A fix needs a test that fails without it. Check that it does: undo the fix, run the test, and see
it fail.

## Rules the tests enforce

| Test | Fails when |
| --- | --- |
| `TestPermissionsPage` | the code makes an AWS call that [Permissions and costs](../permissions.md) does not list, or the page's policy lacks its permission |
| `TestDocsAreGenerated` | the keys, the marks, or a screen page's Keys table differ from the code |
| the `checkFits` calls | a screen does not fit 80×24 |

## A new AWS call

1. Make sure it only reads. Look at the IAM action in AWS's docs.
2. Write it as a plain function, like the ones in `internal/inventory`, and pass it to the app with
   a `With...` method, as in `main.go`. Give `internal/demo` a made-up version.
3. Add it to [Permissions and costs](../permissions.md): the policy, the screen table, and the cost
   table if AWS bills for it.
4. If AWS bills for it, it must ask first, with what it costs.

## The docs

The site is in `docs/`, built by [Zensical](https://zensical.org) 0.1.6 from `zensical.toml`.
`docs/design.md`, `docs/mockups.html`, and `docs/README.md` are for developers and are left out of
the site. `docs/README.md` says which change touches which page.

Changed a key, a help note, or a mark? Run docgen, then commit what it changes:

```bash
go run ./internal/docgen
```

It writes `docs/reference/keys.md`, the marks in the glossary, and the Keys table on each screen
page. Text outside its marked blocks is yours to edit.

Build the site with no warnings, with Docker:

```bash
docker run --rm -v "$PWD":/docs zensical/zensical:0.1.6 build --clean --strict
```

Or with Python: `pip install zensical==0.1.6`, then `zensical build --clean --strict`. `--strict`
fails on a broken link. To see it while you write, run
`docker run --rm -p 127.0.0.1:8000:8000 -v "$PWD":/docs zensical/zensical:0.1.6` and open
<http://localhost:8000/binnacle/>.

Screen captures in the docs come from `--demo` at 80×24, as plain text.
