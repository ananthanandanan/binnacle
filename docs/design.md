# Binnacle design

Status: design only, nothing built yet.

A binnacle is the stand in front of a ship's wheel that holds the compass. The helmsman checks it at
a glance. This tool does the same for an AWS account: one look tells you where you stand.

## The problem

Checking an AWS setup by hand means long AWS CLI commands. Is the service up? Did the deploy
finish? What do the logs say? Which settings does production use? The commands are easy to get
wrong, and the answers come back as walls of JSON. Comparing production with staging means running
the same command twice and reading both by eye.

## The idea

A terminal app (a TUI, like `k9s` for Kubernetes or `lazygit` for git) on top of the AWS SDK. You
pick a profile, see your services as a list or a map, select one, and see its status, logs, and
settings. Press `/` to filter and `:` to jump anywhere.

It reads by default and never shows a secret value.

## General by design

Binnacle is a general tool. Nothing about any one company's setup is in the code.

- **Profile at start.** Binnacle lists the profiles in `~/.aws/config` (SSO included) and you pick
  one. `--profile` and `AWS_PROFILE` also work. You can switch profile and region inside the tool.
  The current profile, account, and region always show at the top, so nobody reads production
  thinking it is staging.
- **Discover, don't name.** It lists what the profile can see: clusters, services, App Runner,
  CloudFormation stacks, log groups. No resource names or account IDs in the code.
- **Optional config file for team setup.** `.binnacle.yaml`, in a team repository or the home
  folder. It groups services into products and environments, pairs services for the settings diff,
  and holds wiring rules. Without the file, the tool still works.

## Screens and use cases

Mockups of each screen are in [`mockups.html`](mockups.html). The data there is made up. The
mockups show the optional config file in use, with three made-up products: Storefront, Helpdesk,
and Ledger.

| # | Screen | The question it answers | Needs the config file? |
|---|---|---|---|
| 1 | Home | Is everything up? Status, last deploy, and commit per service and environment, plus a "needs attention" list. | No. Grouping into products does. |
| 2 | Service | What is this service doing? Tasks, deployment, health check, image, size, URL, stack. A **Command behind this** box shows the AWS CLI calls the tool made, so every answer can be checked and the commands learned. | No |
| 3 | Logs | Why did that request fail? Live logs with a filter, a jump to all lines of one request, and a jump to the same time in the other environment. | No |
| 4 | Deploy watch | I pushed. Did it land? Follows the CI run, image push, stack update, task rollout, and health check in order. Can notify when done. | No |
| 5 | Settings diff | What is different between two services? Environment variables side by side. Secret-backed values show a short fingerprint, so you see same or different without the value. Catches "staging uses production's key". | No. You pick any two services, or the config file pairs them. |
| 6 | Wiring check | Are the apps linked correctly? Shared keys match on both sides, every key a service asks for exists in its secret, each linked address answers. | Yes. The checks are rules in the config file. |
| 7 | Who changed what | CloudTrail write actions, newest first, production in red, shared keys marked. | No |
| 8 | Risks and cost | Security gaps, image scan results, unused resources, this month's cost by product and environment. | No. Cost by product does. |
| 9 | Command palette | Press `:` and type a few letters to jump anywhere. Saved views live here. | No |

## How you move through ECS

ECS has three levels, and the tool follows them:

1. **Cluster:** a group that holds services. One cluster can hold many services.
2. **Service:** one app, for example an API. It keeps a set number of copies running and replaces a
   copy that stops.
3. **Task:** one running copy of that app. A one-off job, such as a database migration, is a task
   with no service.

You pick a cluster, then a service, then (only if you need it) one task. Logs, status, and settings
work at the service level (all tasks together) or the task level (one copy).

ECS writes each task to its own log stream, so per-task logs need no extra setup. The service view
merges all streams by time and tags each line with a short task ID. App Runner splits logs by
instance, so the same two views fit.

## Rules it must keep

- **Read only by default.** Any action that changes something (restart a service, run a deploy)
  comes later, needs a typed confirmation, and may never be allowed against production.
- **No secret values on screen, in logs, or in exports.** Reading a secret's key names means reading
  the secret. Binnacle reads it, keeps only the key names and fingerprints, and drops the values at
  once.
- **Ask only for the fields it shows.** Some AWS calls return environment values in full (for
  example, Amplify's app list). Binnacle requests only the fields it displays.
- **Show profile, account, and region on every screen.**
- **Uses only the access of the person running it.** It reads the normal AWS profiles and adds no
  keys of its own.

## How to build it

- **Go**, built into one binary with nothing else to install: no Python, no AWS CLI. One command
  builds it for Mac (Apple chip and Intel) and Linux. Expected size is 20 to 30 MB.
- **Bubble Tea** and **Lip Gloss** for the screens. **AWS SDK for Go v2** for the data. It reads
  `~/.aws` profiles, SSO included.
- Caches answers for a few seconds, so moving between screens is fast and AWS calls stay cheap.
- An **export** command writes a snapshot (settings diff, risks) as Markdown or HTML, with no secret
  values.

Rejected: Bash (needs the AWS CLI, `jq`, and `fzf` installed, and the diff screen is painful),
Python with PyInstaller (large file, slow to start), Rust with Ratatui (works, but slower to write).

## Phases

1. Profile picker, Home, list and filter, ECS and App Runner detail, logs, Command behind this.
2. Settings diff and wiring check.
3. Deploy watch, map view, Amplify, RDS, stacks, secrets (names only).
4. Who changed what (CloudTrail), then risks and cost.
5. Maybe: safe actions on non-production only, with confirmation.

## Look before building

Tools that may already cover part of this: `e1s` (a terminal app for ECS), Steampipe (query AWS
with SQL), and `aws logs tail`. Build what they don't do. What sets Binnacle apart: the settings
diff with fingerprints, wiring rules, the product view across services, and Command behind this.

## Before publishing

- No company details in the repository or its git history: no real account IDs, resource names, or
  configs from a real setup. Made-up examples only.
- Pick a license (MIT is the current default).
- Teams using it should give each person their own read-only AWS access (an IAM user or an SSO
  role). A shared key with write access defeats the "read only" promise and hides who did what.

## Open questions

- Terminal only, or also a small live local web page for sharing during a call?
- Config file format and where it is looked up (current folder, then home folder?).
