# Binnacle design

Status: phases 1 and 2 are built. Phase 3 is mostly built: Deploy watch (ECS), and the stacks,
databases, and secret names lists. Phase 4 is built: Who changed what, and Risks and cost.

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
  folder (or `--config FILE`). Without it, Binnacle groups services into products and environments
  by AWS tags (`Environment`, `Application`, `Component`), then the words in their names
  (`storefront-prod-api`), then the ECS cluster's name, then the profile's name. The file adds a team's own words, like `live`
  for production, and products whose names differ. If any source says production, it is
  production. When nothing says, `unmarked:` in the file decides, or else a plain name whose
  product is also in staging is guessed to be production (production names are often plain). See
  [`config.md`](config.md) for the keys and examples.
- **Environment badge.** The top bar ends with the environment: red PRODUCTION, amber STAGING,
  green DEV, blue for a team's own, grey for an unknown tag value, and a grey `?` when some
  services on Home have no environment, so the bar never looks complete when it is not. On a service's screens it is that
  service's; elsewhere, every environment found on Home. One profile may hold several environments.

## Screens and use cases

Mockups of each screen are in [`mockups.html`](mockups.html). The data there is made up. The
mockups show the optional config file in use, with three made-up products: Storefront, Helpdesk,
and Ledger.

| # | Screen | The question it answers | Needs the config file? |
|---|---|---|---|
| 1 | Home | Is everything up? With more than one environment, a grid: a row per product, a column per environment, each cell its parts with their state and the newest version and age (`←→` environment, `enter` open, `tab` the plain list). Below or, when it fits at 120 columns or more, beside it: Needs attention, with services in trouble, the risks from the free database and stack reads, and the month's cost if read. "Read at" shows when. | No. Tags, names, or the config file sort the grid. |
| 2 | Service | What is this service doing? Tasks, deployment, health check, image, size, URL, stack. Its product's other services and databases, by environment, as a column on the left (100 columns or wider, adding logins, files, and websites, stacks, and secret counts) or a line at the top. A login (Cognito user pool), files (S3 bucket in the region), or website (Amplify branch) is the product's by its name or tags, or because one of the product's stacks made it (`cloudformation:ListStackResources`). These are read once per profile and region, free but for `s3:ListBuckets` (about $0.005 per 1,000); `[` and `]` move through its rows and the right side follows (a service opens; a database, stack, or the secrets show their details, secrets as names and keys only, one from another environment marked); `enter` opens that row's list with it picked, and `esc` comes back. A **Command behind this** box shows the AWS CLI calls the tool made, so every answer can be checked and the commands learned. | No |
| 3 | Logs | Why did that request fail? Live logs with a filter, a jump to all lines of one request, and a jump to the same time in the other environment. | No |
| 4 | Deploy watch | I pushed. Did it land? `w` on an ECS service follows the rollout step by step: the new version and its image, new tasks starting, the load balancer's health checks (`elasticloadbalancing:DescribeTargetHealth`), the old version stopping, and done or failed with AWS's reason. It reads again every 5 seconds until the deploy ends. Later: the CI run, image push, and stack update before it, App Runner, and a notice when done. | No |
| 5 | Settings diff | What is different between two services? Environment variables side by side. Secret-backed values show a short fingerprint, so you see same or different without the value. Catches "staging uses production's key". | No. You pick any two services, or the config file pairs them. |
| 6 | Wiring check | Are the apps linked correctly? `v` on the Settings diff reads the secrets on it, after asking, and shows which values match, which differ, which match under another name (a shared secret like Storefront's `LEDGER_SHARED_SECRET` and Ledger's `STOREFRONT_SHARED_SECRET`), and which keys a service asks for that its secret lacks. `m` links two settings by hand, for a shared secret changed on one side only: the pair then shows "should match" when the values differ. `v` on the Service screen checks one service's secret keys. `e` on the Service screen shows the app in every environment: one column per service of the same app in every profile (the same name, or the same name without words like dev, staging, or prod), with equal values given the same letter (`A B B`), the odd one out colored, and a missing key first. | No. You pick the two services. |
| 7 | Who changed what | `:changes`, or `h` on the Service screen for one service. CloudTrail write actions (`cloudtrail:LookupEvents` with ReadOnly = false; free, about 2 calls a second, so one page of 50 at a time), newest first: when, who (the SSO login name, an IAM user, root, or AWS itself), action, and resource. A change to production (by the resource's name, or the profile) in red. A secret that more than one service on Home uses is marked. `enter` shows the full event with the request's field names only, since a request can hold settings and secrets (a task definition records every environment variable). The screen says that new events take 5 to 15 minutes to appear, that only this region and global (IAM) events show, and that only the last 90 days are kept. Later: group by person, and mark an access key shared by several people. | No |
| 8 | Risks and cost | `:risks` and `:cost`, one screen with two tabs. Risks, from free calls only: databases open to the internet or not encrypted (high in production), a production database in one zone, stopped databases (and whether any service names them), failed or stuck stacks, a service reading a secret from another account, and ECR image scans with critical or high findings (`ecr:DescribeImageScanFindings`). Each says how to fix it. Cost: this month so far and last month by AWS service, from one `ce:GetCostAndUsage` call, which AWS bills at $0.01; read only when the user presses `$` and says yes, kept until the app quits, never written to a file, and a missing permission is explained. Later: cost by product and environment (needs tags or the config file), security groups open to the world, and secrets no service uses (listing them is billed). | No. Cost by product will. |
| 9 | Command palette | Press `:` and type a few letters to jump anywhere: Home, a service, `stacks`, `databases`, `secrets`, `profile NAME` to switch profile, `region NAME` to look at the same profile in another region. Saved views may live here later. | No |
| 10 | Stacks, databases, secret names | Lists reached from the palette. Stacks: status, worst first, and why one failed. Databases: engine, size, Multi-AZ, encryption, open to the internet, and which services have its address in their settings. Secret names (never values): when each changed and was last read, whether it rotates, and which services use it, so unused ones stand out. The Service screen's Links section shows its stack and database. `secretsmanager:ListSecrets` is billed (about $0.05 per 10,000 calls); the rest is free. | No |
| 11 | How services are sorted | `:groups`: each service's product, environment, and part, and where the environment came from (config, a tag, the name, or the profile). Shows which config file is in use. Reads nothing new. | No. The file changes the answer. |

## How the screens connect

The keys come from the mockups. Arrows show the main paths. Three rules apply everywhere, so the
map leaves them out:

- `esc` goes back one screen. On Home, `q` quits.
- `:` opens the command palette from any screen. From there, `enter` jumps to any screen.
- `?` shows the keys for the current screen.

```mermaid
flowchart LR
    start([binnacle starts]) -->|"--profile or AWS_PROFILE set"| home
    start -->|"no profile given"| picker
    picker["Profile picker<br/>(profiles in ~/.aws/config)"] -->|"enter"| home

    home["1 · Home<br/>all services, needs attention"]
    home -->|"enter on a service"| service
    home -->|"e"| home_env["Home, other environment"]

    service["2 · Service<br/>tasks, deploy, health, settings"]
    service -->|"l"| logs
    service -->|"d"| diff
    service -->|"e"| across["Every environment<br/>one app, a column per environment"]
    service -->|"v, then y"| keys["Secret keys<br/>is every key there?"]
    service -->|"w"| watch
    service -->|"tab / s"| service_tabs["Service tabs<br/>(settings, tasks, ...)"]

    logs["3 · Logs<br/>live, filtered"]
    logs -->|"r"| logs_req["All lines of one request"]
    logs -->|"t"| logs_prod["Same time in the other environment"]

    diff["5 · Settings diff<br/>two services side by side"]
    diff -->|"p"| diff_pick["Pick another service"]
    diff -->|"v, then y"| wiring["6 · Wiring check<br/>secrets read, values compared"]

    home -->|"enter on a needs-attention item"| checks
    palette["9 · Command palette (:)"] -->|"enter"| checks

    subgraph checks ["Reached from Home or the palette"]
        watch["4 · Deploy watch"]
        changes["7 · Who changed what"]
        risks["8 · Risks and cost"]
    end

    watch -->|"l"| logs
    changes -->|"enter"| change_event["Full CloudTrail event"]
    risks -->|"enter"| risk_detail["Details and how to fix"]
```

Profile and region are switched in the palette (`profile NAME`, `region NAME`), with no keys of
their own.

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
  once. Only the Wiring check does this, only on `v` (Settings diff or Service screen), and only
  after the user says yes to the list of secrets it will read. Each secret is read once, at most 5
  at a time. Fingerprints use a key made fresh each run, so they mean nothing after Binnacle quits.
  This needs
  `secretsmanager:GetSecretValue` (or `ssm:GetParameter`), plus `kms:Decrypt` for a secret with its
  own KMS key; a secret that cannot be read says so on its row.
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

1. Profile picker, Home, list and filter, ECS and App Runner detail, logs, Command behind this,
   the `:` palette, image tags on Home, Logs `t`, and the Tasks screen. (Built.)
2. Settings diff and wiring check. (Built.)
3. Deploy watch (built for ECS, without CI), RDS, stacks, and secret names (built: `:stacks`,
   `:databases`, `:secrets`, and the Links section on the Service screen), map view, Amplify.
4. Who changed what (CloudTrail), then risks and cost. (Built.)
4b. Products and environments: tags, names, the config file, the top bar badge, `:groups`.
   (Built.) The Service screen's product column or line, with `[` `]`. (Built.) The Home grid of
   products by environment, with risks in Needs attention. (Built.)

Next, in this order:

1. (Done by the owner.) Check phases 4 and 4b against a real account. The demo cannot show the edge cases. Open
   questions: whether CloudTrail's per-service lookup needs the full ARN, and whether IAM events
   show outside us-east-1.
2. (Built.) Login, files, and website as parts of a product (Cognito, S3, Amplify), in the Service
   column and the Home grid, for each environment.
3. (Built.) Link a database to the services that read its address from a secret, without reading
   it: the database's own RDS secret named in their settings, the same CloudFormation stack, a
   stack export their stack imports, or a secret made by a stack that imports the database's
   export. Each link says how it was found; a service with a database address in a secret that
   nothing links shows `db?` with the reason.
4. `guess: false` in the config file, for teams whose plain names are not production. (Built.)

Later: CPU and memory on the Service screen (CloudWatch bills it, so it asks first), the map view,
Amplify, export, and `o` to open the AWS console page for what is on screen (useful only as a
way out, since Binnacle exists so you need the console less).

5. Maybe: safe actions on non-production only, with confirmation.

## Look before building

Tools that may already cover part of this: `e1s` (a terminal app for ECS), Steampipe (query AWS
with SQL), and `aws logs tail`. Build what they don't do. What sets Binnacle apart: the settings
diff with fingerprints, the Wiring check, the product view across services, and Command behind this.

## Before publishing

- No company details in the repository or its git history: no real account IDs, resource names, or
  configs from a real setup. Made-up examples only.
- Pick a license (MIT is the current default).
- Teams using it should give each person their own read-only AWS access (an IAM user or an SSO
  role). A shared key with write access defeats the "read only" promise and hides who did what.

## Open questions

- Terminal only, or also a small live local web page for sharing during a call?
- Config file format and where it is looked up (current folder, then home folder?).
