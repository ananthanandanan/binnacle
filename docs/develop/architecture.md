# How it is built

Binnacle is one Go program: a [Bubble Tea](https://github.com/charmbracelet/bubbletea) app, styled
with [Lip Gloss](https://github.com/charmbracelet/lipgloss), reading AWS with the
[AWS SDK for Go v2](https://github.com/aws/aws-sdk-go-v2). This page is the map. The design and
the reasons behind it are in `docs/design.md` in the repo.

## The rules the code keeps

- **Read only.** No call that creates, changes, or deletes. `permissions_test.go` finds every SDK
  call in the code and fails until [Permissions and costs](../permissions.md) lists it.
- **No secret value kept.** Only `internal/secrets` reads a value, and it keeps fingerprints.
- **Billed calls ask first.** Cost and `:secrets` wait for a yes.
- **Nothing on disk, nothing sent anywhere but AWS.**

## The parts

| Where | What it does |
| --- | --- |
| `main.go` | reads the flags, finds the profiles and the config, and hands the app its AWS functions |
| `version.go` | what `--version` prints |
| `internal/ui` | every screen. `app.go` holds the `App` model and its `Update`; each screen has its own file and test file. |
| `internal/awsprofile` | reads `~/.aws/config` and `~/.aws/credentials` into a list of profiles, and picks one |
| `internal/awscfg` | loads the SDK settings for a profile, the same way for every call, and carries a region picked with `:region` |
| `internal/awsid` | `sts:GetCallerIdentity`, and turns any AWS error into a sentence and a fix |
| `internal/cache` | keeps answers for 10 seconds; `r` skips it |
| `internal/inventory` | services, stacks, databases, logins, files, sites, tasks, rollouts, and how a database links to its services (`dblinks.go`) |
| `internal/groups` | products and environments, from the config, tags, names, then the profile |
| `internal/settings` | a service's settings, and the Settings diff and Every environment comparisons |
| `internal/secrets` | the Wiring check: reads a value, keeps fingerprints, drops the value |
| `internal/logs`, `internal/changes`, `internal/risks`, `internal/cost` | each screen's own AWS reads |
| `internal/palette` | the `:` palette's items and how typing ranks them |
| `internal/demo` | the made-up data behind `--demo` and most UI tests |
| `internal/docgen` | writes the keys and marks into the docs |

## How a screen gets its data

The `ui` package never imports the AWS SDK. It gets plain functions, each with the same shape:

```go
type ListFunc func(ctx context.Context, profile string) (Snapshot, error)
```

`main.go` hands the app the real ones, and `--demo` hands it the demo ones:

```go
app = withCache(app, awsid.Lookup, inventory.List, inventory.Describe).WithLogs(logs.Read)...
app = withCache(app, demo.Lookup, demo.List, demo.Detail).WithLogs(demo.Logs)...
```

So every screen runs the same on made-up data, and the tests drive the real UI without AWS.

A read runs as a Bubble Tea command, with a timeout, off the UI's goroutine. Its answer comes back
as a message that names the profile and region it was for. `Update` drops an answer for a profile
or region that is no longer picked, so a slow read can never paint over a newer screen.

A region picked with `:region` travels in the context (`awscfg.WithRegion`). The cache keys
include it, so an answer for one region is never shown for another.

## How keys reach a screen

`App.Update` handles every message. For a key press, in order:

1. `ctrl+c` quits, always.
2. The palette, if open, takes the key.
3. `?` opens the help, which takes keys until it closes.
4. `:` opens the palette.
5. Otherwise the key goes to the screen showing, like `updateHome` or `updateLogs`.

`esc` goes back to where you came from. A screen that can be opened from several places keeps
where it came from.

## Products and environments

`internal/groups` decides each service's product, part, and environment. It tries, in order: the
config file, then tags, then the service's name, its cluster's name, and the profile's name. If
any of them says production, the environment is production: showing a production service as
staging is the one mistake it must never make. With no answer, it uses the config's `unmarked`,
then a guess. It records where each answer came from, which `:groups` shows. See
[Products and environments](../concepts/products-and-environments.md).

## The docs

The site is built by [Zensical](https://zensical.org) from `docs/`, with `zensical.toml`.
`internal/docgen` writes from the code:

- `docs/reference/keys.md`, from each screen's help (`internal/ui/help.go`, `internal/ui/docs.go`);
- the marks table in `docs/reference/glossary.md`, from the legend (`internal/ui/marks.go`);
- the Keys table on each screen page, between `<!-- keys: TITLE -->` and `<!-- end of keys -->`.

`TestDocsAreGenerated` fails when they drift. See [Development](development.md#the-docs).
