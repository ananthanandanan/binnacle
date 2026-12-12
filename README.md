<p align="center">
  <img src="docs/assets/logo.svg" width="120" alt="Binnacle logo: a compass needle on a cream tile">
</p>

<h1 align="center">Binnacle</h1>

<p align="center">A read-only terminal app for looking at an AWS account at a glance.<br>
Services, deploys, logs, settings, and who changed what, without the AWS console.</p>

<p align="center">
  <a href="https://ananthanandanan.github.io/binnacle/"><b>Docs</b></a> ·
  <a href="https://ananthanandanan.github.io/binnacle/start/install/"><b>Install</b></a> ·
  <a href="https://ananthanandanan.github.io/binnacle/start/tour/"><b>Tour</b></a> ·
  <a href="https://ananthanandanan.github.io/binnacle/guides/why-did-my-deploy-fail/"><b>Guides</b></a> ·
  <a href="https://github.com/ananthanandanan/binnacle/discussions"><b>Discussions</b></a>
</p>

<!-- The status bar: pieces made by .github/badges.py, kept on one line so they touch. -->
<p align="center"><a href="https://ananthanandanan.github.io/binnacle/"><img src="https://ananthanandanan.github.io/binnacle/badges/name.svg" alt="binnacle" height="24"></a><a href="https://github.com/ananthanandanan/binnacle/releases/latest"><img src="https://ananthanandanan.github.io/binnacle/badges/release.svg" alt="Latest release" height="24"></a><a href="go.mod"><img src="https://ananthanandanan.github.io/binnacle/badges/go.svg" alt="Go version" height="24"></a><a href="LICENSE"><img src="https://ananthanandanan.github.io/binnacle/badges/license.svg" alt="License" height="24"></a><a href="https://ananthanandanan.github.io/binnacle/start/install/"><img src="https://ananthanandanan.github.io/binnacle/badges/platform.svg" alt="macOS and Linux" height="24"></a><a href="https://github.com/ananthanandanan/binnacle/actions/workflows/ci.yml"><img src="https://ananthanandanan.github.io/binnacle/badges/build.svg" alt="Build status" height="24"></a><a href="https://github.com/ananthanandanan/homebrew-tap"><img src="https://ananthanandanan.github.io/binnacle/badges/brew.svg" alt="Homebrew tap" height="24"></a></p>

<p align="center">
  <img src="docs/assets/demo.gif" alt="Binnacle's demo: Home with each product by environment, a service, its logs, and staging next to production">
</p>

A binnacle is the stand in front of a ship's wheel that holds the compass. Binnacle does the same
for AWS: pick a profile, see your services, and check their status, logs, and settings without
long AWS CLI commands or walls of JSON. One Go binary: no AWS CLI, no runtime, no telemetry.

## What it answers

One screen per question:

| Question | Where |
| --- | --- |
| What runs where, and is it healthy? | Home: every product in every environment, and what needs attention |
| Why did this deploy fail? | Service, Tasks, and Deploy watch (`w`) |
| What do the logs say? | Logs (`l`): filter, follow, one request, the same time in another environment |
| Is staging set up like production? | Settings diff (`d`) and Every environment (`e`) |
| Is this app wired up right? | The Wiring check (`v`): missing secret keys, shared secrets that differ |
| Who changed this, and when? | Who changed what (`h`, `:changes`), from CloudTrail |
| What should I fix, and what does it cost? | Risks and cost (`:risks`, `:cost`) |

Binnacle sorts each service and database into a product, an environment, and a part, from your
tags and names, and marks production in red. Each screen shows the AWS CLI commands that read the
same data.

## What it never does

- **Change anything.** It only reads: no AWS call creates, changes, or deletes. Every call is
  listed in [Permissions and costs](https://ananthanandanan.github.io/binnacle/permissions/), with
  a read-only IAM policy.
- **Show a secret's value.** Only names and keys. The Wiring check reads values to compare them,
  after you say yes, and keeps only fingerprints.
- **Spend money behind your back.** The few billed calls ask first and say what they cost. The
  one exception, listing S3 buckets, costs about $0.000005 a call and can be turned off.
- **Phone home.** It talks to AWS and nothing else, and writes nothing to disk.

## Try it

```bash
brew install ananthanandanan/tap/binnacle              # macOS
go install github.com/ananthanandanan/binnacle@latest  # or with Go 1.27 or newer
binnacle --demo
```

`--demo` shows made-up data and makes no AWS calls. Without it, Binnacle uses the profiles in
`~/.aws/config`, SSO included. You don't need the AWS CLI. Release binaries, building from source,
and the macOS warning are on the [Install](https://ananthanandanan.github.io/binnacle/start/install/)
page.

Then:

- [First run](https://ananthanandanan.github.io/binnacle/start/first-run/): profiles, logins,
  and regions.
- [A 5-minute tour](https://ananthanandanan.github.io/binnacle/start/tour/) of the main screens.
- [Guides](https://ananthanandanan.github.io/binnacle/guides/why-did-my-deploy-fail/) for common
  tasks, and the [config file](https://ananthanandanan.github.io/binnacle/config/) for your own
  environment words.

## Contributing

Start with a [discussion](https://github.com/ananthanandanan/binnacle/discussions), then read
[`CONTRIBUTING.md`](CONTRIBUTING.md) and the
[development guide](https://ananthanandanan.github.io/binnacle/develop/development/). Report
security problems privately through [`SECURITY.md`](SECURITY.md).

## License

[MIT](LICENSE)
