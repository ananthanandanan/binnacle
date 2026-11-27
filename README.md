# Binnacle

A read-only terminal app for looking at an AWS account at a glance.

A binnacle is the stand in front of a ship's wheel that holds the compass. This tool does the same
for AWS: pick a profile, see your services, and check their status, logs, and settings without
long AWS CLI commands or walls of JSON.

> **Status:** early. The project builds, but there is nothing useful to run yet.

## What it will do

- List your AWS profiles (SSO included) and show the profile, account, and region on every screen.
- Show ECS and App Runner services with their status, last deploy, logs, and settings.
- Compare the settings of two services side by side. Secret values are never shown, only short
  fingerprints, so you can tell "same" from "different".
- Show the AWS CLI commands behind every screen, so you can check each answer and learn the
  commands.

It only reads. It never creates, changes, or deletes anything in AWS, and it never shows a secret
value.

See [`docs/design.md`](docs/design.md) for the full design and
[`docs/mockups.html`](docs/mockups.html) for screen mockups.

## Build

You need [Go](https://go.dev/dl/) 1.27 or newer.

```bash
go build
./binnacle
```

This gives one binary with nothing else to install. You don't need the AWS CLI.

## License

[MIT](LICENSE)
