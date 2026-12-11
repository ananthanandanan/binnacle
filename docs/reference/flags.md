# Flags and environment

Everything you can pass to `binnacle` when you start it, what it reads from your shell, and what
it says when it cannot start.

## Flags

```text
Usage: binnacle [--profile NAME] [--config FILE] [--demo] [--version]
```

| Flag | Does |
| --- | --- |
| `--profile NAME` | start on this profile, without the picker. Wins over `AWS_PROFILE`. |
| `--config FILE` | read this [config file](../config.md), instead of `./.binnacle.yaml`, then `~/.binnacle.yaml` |
| `--demo` | show made-up data. Reads no AWS files and makes no AWS calls. |
| `--version` | print the version, the commit, and the commit's date, and stop |
| `-h`, `--help` | print the usage and the flags, and stop |

One dash or two both work: `-profile acme-dev` is the same as `--profile acme-dev`. The help
prints the flags with one dash. Binnacle takes no other arguments: `binnacle acme-dev` stops with
`unexpected argument "acme-dev"`. Use `--profile acme-dev`.

### With `--demo`

- `--profile` picks one of the five demo profiles (`acme-dev`, `acme-staging`, `acme-prod`,
  `acme-sandbox`, `acme-main`).
- `AWS_PROFILE` is ignored, since it names a real profile.
- A config file is read only when you name one with `--config`, so the demo looks the same on
  every machine.

### `--version`

A release build says its version, the commit it was built from, and that commit's date. A build
from `go install` knows its version once a release exists. A `go build` in a git checkout knows
its commit and date, and adds `with changes not committed` when the checkout had changes. Anything
else says `binnacle dev`. See [Install](../start/install.md#check-it-works).

## Environment variables

Binnacle reads these, as the AWS CLI does:

| Variable | Does |
| --- | --- |
| `AWS_PROFILE` | the profile to start on, when `--profile` is not given. Ignored with `--demo`. |
| `AWS_CONFIG_FILE` | where the AWS config file is, instead of `~/.aws/config`. `~` is expanded. |
| `AWS_SHARED_CREDENTIALS_FILE` | where the credentials file is, instead of `~/.aws/credentials`. `~` is expanded. |
| `AWS_REGION` | the region for **every** profile, instead of each profile's own. The picker and the top bar show it. |
| `AWS_DEFAULT_REGION` | the same, when `AWS_REGION` is not set |

A region picked in the app with `:` then `region NAME` wins over both, for that profile. With no
region anywhere, Binnacle uses `us-east-1`, and the top bar says `no region set`. See
[First run](../start/first-run.md#regions).

The AWS SDK reads the rest of its usual settings itself, like the SSO token cache. Binnacle always
names the profile it uses, so that profile's own login is used even when `AWS_ACCESS_KEY_ID` is
set in your shell.

Binnacle reads no other variable of its own, and writes nothing to disk.

## When it cannot start

Each message starts with `binnacle:`, and Binnacle exits with code 1.

| Message | What to do |
| --- | --- |
| `profile "acme-dvi" (from --profile) was not found.` then `Profiles found: ...` | a typo: pick a name from the list. It says `from AWS_PROFILE` when the name came from there. |
| `no AWS profiles found.` then the two files it looked in | add a profile, for example with `aws configure sso` |
| `reading AWS profiles: ...` | the AWS config or credentials file could not be read |
| `reading the config file: .binnacle.yaml: line 2: unknown key "nme" (see docs/config.md for the keys)` | fix the key; see [the keys](../config.md#the-keys) |
| `reading the config file: ...: "x" should be true or false` | `guess` and `buckets` take `true` or `false` |
| `reading the config file: ...: unmarked: "x" is not an environment: ...` | `unmarked` takes an environment listed under `environments`, or a usual word like `production` |
| `reading the config file: ...: environments: entry 2 has no name` (or `products`, `parts`) | give every entry a `name` |
| `reading the config file: ...: environments: "staging" is listed twice` | list each environment once |
| `reading the config file: open ...: no such file or directory` | the file named with `--config` does not exist |
| `unexpected argument "..."` | Binnacle takes flags only |

A flag Binnacle does not know, like `--profle`, prints `flag provided but not defined` and the
usage, and exits with code 2. `--help` and `--version` exit with code 0.

A login that has expired is not a start-up error: Binnacle starts, and Home says what went wrong
and the command that fixes it. See [First run](../start/first-run.md#log-in).
