# Binnacle

A read-only terminal app for looking at an AWS account at a glance.

A binnacle is the stand in front of a ship's wheel that holds the compass. This tool does the same
for AWS: pick a profile, see your services, and check their status, logs, and settings without
long AWS CLI commands or walls of JSON.

> **Status:** early but usable. Home, Service, Logs, the Settings diff, the Wiring check, and Deploy
> watch (ECS), the stacks, databases, and secret names lists, Who changed what (CloudTrail), and
> Risks and cost work.

**Docs:** [ananthanandanan.github.io/binnacle](https://ananthanandanan.github.io/binnacle/): install, a
5-minute tour, and every AWS call it makes.

## What it will do

- List your AWS profiles (SSO included) and show the profile, account, and region on every screen.
- Show which environment you are looking at, as a badge in the top bar: PRODUCTION in red,
  STAGING in amber, DEV in green. It works when one profile holds several environments
  (`storefront-staging-api` and `storefront-prod-api` side by side): Home shows every environment
  it found, and a service's screens show only its own. Binnacle reads the environment from AWS tags
  (`Environment`, `Application`, `Component`), then from the words in the name, then the ECS
  cluster's name, then the profile's name. If any of them says production, it is production. A plain name next to a
  `-staging` twin (`storefront` and `storefront-staging`) is guessed to be production, and a grey
  `?` badge shows when some services say no environment. `:groups` shows how each
  service was sorted, and why. Most setups need no config; for your own words, like `live`, see
  [`docs/config.md`](docs/config.md).
- Show ECS and App Runner services with their status, last deploy, image tag (often the commit),
  logs, and settings.
- See every product in every environment at once: when a profile holds more than one environment,
  Home opens on a grid, a row for each product and a column for each environment, each cell with
  its parts and their state (`● api 1/1 ● web ● db`), then the newest version and its age. `←→`
  pick an environment, `enter` opens it, and `tab` switches to the plain list. Needs attention
  adds the risks found in the databases and stacks (free calls), and this month's cost if you
  read it. At 120 columns or more it sits beside the grid when everything fits.
- Show a service's product next to it: its other services and databases, by environment
  (`storefront · STAGING [api] web db · PRODUCTION api web db`). On a screen 100 columns or wider
  it is a column on the left, which also lists the product's logins (Cognito user pools), files
  (S3 buckets), and websites (Amplify branches), its stacks with their health, and how many
  secrets each environment reads. A login, bucket, or website belongs to the product when its
  name or tags say so, or when one of the product's stacks made it, whatever its name. `[` and `]` move through its rows, and the right side
  follows: a service opens, and a database, stack, or the secrets show their details there (for
  secrets, names and keys only, with one from another environment marked). `enter` opens that
  row's list with it picked; `esc` comes back.
  It reads them once per profile and region (`rds:DescribeDBInstances`, `rds:DescribeDBClusters`,
  `cloudformation:DescribeStacks`, `cognito-idp:ListUserPools`, `amplify:ListApps` and
  `ListBranches`, all free, and `s3:ListBuckets`, which S3 bills as a list request: about $0.005
  per 1,000), and which of these the product's stacks made (`cloudformation:ListStackResources`,
  free, one call per stack). On Home, the grid's cells name them too ("files login site"), or
  count them ("+3") when the screen is narrow.
- Show an ECS service's tasks (`t` on a service): which are running or starting, and why recent
  ones stopped, with each container's exit code. `l` reads one task's logs.
- Watch an ECS deploy (`w` on a service): the new version and its image, new tasks starting, the
  load balancer's health checks, the old version stopping, and done or failed with AWS's reason.
  It reads again every 5 seconds until the deploy ends. Health checks need
  `elasticloadbalancing:DescribeTargetHealth`; every call it makes is free.
- List CloudFormation stacks (`:stacks`, worst first, with why one failed), RDS databases
  (`:databases`: engine, Multi-AZ, encryption, open to the internet, and which services use each,
  and how that is known: the address in plain settings, the database's own RDS secret in a
  service's settings, one CloudFormation stack that made both, a stack export the service's stack
  imports, or a secret the service reads that was made by a stack importing the database's
  export (a shared stack, a product's base stack, and a service stack, say);
  `cloudformation:ListExports` and `ListImports`, free, and no secret value read). When a service
  reads a database address from a secret and none of these links it, the product column and the
  Home grid show `db?`, and its details say why,
  and secret names (`:secrets`: Secrets Manager and Parameter Store, names only, and which
  services use each). The Service screen shows the stack that made the service and the database
  its settings point at. Listing secrets calls `secretsmanager:ListSecrets`, which AWS bills at about
  $0.05 per 10,000 calls; every other call here is free.
- See who changed what (`:changes`, or `h` on a service for its own): CloudTrail's write actions,
  newest first, with who did it (the SSO login name, an IAM user, root, or AWS itself), the action,
  and the resource. Changes to production show in red, and a secret that more than one service uses is
  marked. `enter` shows the full event, with the request's field names only: a request can hold
  settings and secrets, so no value is shown. It calls `cloudtrail:LookupEvents`, which is free,
  one page of 50 at a time. New events take 5 to 15 minutes to show, and CloudTrail keeps the
  last 90 days of this region plus global (IAM) events.
- See what to fix (`:risks`): databases open to the internet or not encrypted, a production
  database in one zone (production by its name, tags, or profile), stopped databases, failed or stuck stacks, a service reading a secret from
  another account (like staging using production's key), and images whose ECR scan found critical
  or high vulnerabilities. Each risk says how to fix it, and `enter` opens the service it is about.
  Every call behind it is free.
- See what the account costs (`:cost`, or `$` on the risks screen): this month so far and last
  month, by AWS service. Cost Explorer bills **$0.01 for each call**, so Binnacle reads cost only
  when you press `$` and say yes, makes one `ce:GetCostAndUsage` call, and keeps the answer until
  you quit. If your login may not read cost, it says which permission is missing.
- In the logs, `t` jumps to the same time in the same app's other environments.
- Compare the settings of two services side by side. Secret values are never shown, only short
  fingerprints, so you can tell "same" from "different".
- Check that two apps are linked correctly (the Wiring check): press `v` on the comparison to read
  the secrets on it and see which values match, which differ, which match under another name (a
  shared secret), and which keys a service asks for that its secret lacks. `m` links two settings
  with different names, for a shared secret changed on one side only. `v` on one service checks its
  secret keys alone. It lists the secrets it will read and asks first. It needs
  `secretsmanager:GetSecretValue` (or `ssm:GetParameter`), and `kms:Decrypt` for secrets with their
  own KMS key. Try it with made-up data: `./binnacle --demo`.
- See one app in every environment (`e` on a service): a column for each profile or environment,
  equal values given the same letter (`A B B`), so the odd one out stands out.
- Jump anywhere with `:` (the command palette): type a few letters of a service, `profile NAME`, or
  `region NAME`. A region picked this way applies to the current profile until you pick another
  profile.
- Show the AWS CLI commands behind every screen, so you can check each answer and learn the
  commands.

It only reads. It never creates, changes, or deletes anything in AWS, and it never shows a secret
value. [`docs/permissions.md`](docs/permissions.md) lists every AWS call it makes, a ready IAM
policy, and the few calls that cost money.

See [`docs/design.md`](docs/design.md) for the full design and
[`docs/mockups.html`](docs/mockups.html) for screen mockups.

## Build

You need [Go](https://go.dev/dl/) 1.27 or newer.

```bash
go build
./binnacle
```

This gives one binary with nothing else to install. You don't need the AWS CLI.
`./binnacle --version` says which commit it was built from.

For a smaller binary, like the release ones, leave out the debug data:

```bash
go build -trimpath -ldflags "-s -w"
```

`./binnacle --demo` shows made-up data and makes no AWS calls. The demo profile `acme-main` holds
staging and production in one account.

To use a config file somewhere other than `./.binnacle.yaml` or `~/.binnacle.yaml`, pass
`--config FILE`. See [`docs/config.md`](docs/config.md).

## Contributing

Start with a [discussion](https://github.com/ananthanandanan/binnacle/discussions), and read
[`CONTRIBUTING.md`](CONTRIBUTING.md). Security problems go privately through
[`SECURITY.md`](SECURITY.md).

## License

[MIT](LICENSE)
