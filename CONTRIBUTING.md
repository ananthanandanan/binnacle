# Contributing to Binnacle

Thanks for wanting to help. Check the existing
[discussions](https://github.com/ananthanandanan/binnacle/discussions),
[issues](https://github.com/ananthanandanan/binnacle/issues), and
[pull requests](https://github.com/ananthanandanan/binnacle/pulls) first.

**Only the maintainer opens issues.** Start a discussion: a bug in
[Q&A](https://github.com/ananthanandanan/binnacle/discussions/new?category=q-a), an idea in
[Ideas](https://github.com/ananthanandanan/binnacle/discussions/new?category=ideas). Once it is
clear and confirmed, the maintainer turns it into an issue.

Read the [Code of Conduct](CODE_OF_CONDUCT.md) too. It covers noise and AI use.

## Non-negotiables

The full list is in [`AGENTS.md`](AGENTS.md). It applies to people exactly as it does to AI agents.
In short:

- **Read only.** No AWS call that creates, changes, or deletes anything.
- **Never show a secret value**, anywhere, including tests.
- **Ask before a billed call**, with a note on what it costs.
- **No real account data** in code, tests, docs, screenshots, or commit messages. Use the demo's
  made-up names (Storefront, Helpdesk, Ledger, `acme-dev`, `123456789012`).
- **A new AWS call is listed in [`docs/permissions.md`](docs/permissions.md).** A test fails until
  it is.

## Setup

You need [Go](https://go.dev/dl/) 1.27 or newer. Nothing else.

```bash
go build
./binnacle --demo
```

`--demo` shows made-up data and makes no AWS calls. Use it for almost all work and for every
screenshot.

## Before you open a pull request

- **Ask first.** Start a discussion and wait for a yes before you build something big. A clean
  patch can still be declined if the feature does not fit.
- **Link an approved issue** with `Closes #<number>`. Docs-only changes need none.
- These pass locally (CI runs them too):

  ```bash
  gofmt -l .          # prints nothing
  go vet ./...
  go test ./...
  ```

- A UI change has a test and fits an 80×24 terminal. A fix has a test that fails without it.
- You used the app with your change in it, in `--demo`.
- Docs your change makes wrong are fixed.
- **Read your own diff top to bottom** before you open the PR.
- **Say if you used AI**, and understand every line. See
  [AI use](CODE_OF_CONDUCT.md#ai-use).

## Pull requests

- Fill in the [template](.github/PULL_REQUEST_TEMPLATE.md).
- One change per pull request.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org): `feat: add a
  filter to :stacks`, `fix: ...`, `docs: ...`. The type picks the changelog group (see
  [Releasing](docs/develop/release.md#the-changelog)).
- A visible change needs a before and after from `--demo`, same terminal size.

## Security

Not in public; see [`SECURITY.md`](SECURITY.md).

## License

[MIT](LICENSE). Your contributions are under the same license.
