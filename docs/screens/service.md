# Service

One service in full: its state, its secret keys, what it is linked to, its deploys, containers,
roles, recent events, and where its logs go. On a wide window, its product sits in a column on the
left.

## Get here and back

- `enter` on a service on Home, in the list or the grid.
- `:` then a few letters of its name, from any screen.
- `enter` on a risk about a service (`:risks`), or on a row of `:databases` or `:secrets` that a
  service uses.
- `[` or `]` in the product column of another service of the same product.

`esc` goes back to where you opened it: Home, a list, Risks, or the service you were on before.
Moving to another service with `[` `]` does not add a step: `esc` still goes back to where you
started.

## What it looks like

```text
 binnacle DEMO (made-up data) · profile acme-main · account 456789012345 · region eu-west-1   STAGING

  / storefront               │ storefront-staging-api  ● ok
                             │ ECS · cluster acme-main · 1/1 tasks running · 0.5 vCPU · 1 GB
  STAGING                    │
  ›● api                 ecs │ Secret keys
   ● web          app runner │   3 settings from 2 secrets · press v to check every key is there
     db                  rds │
     acme-images          s3 │ Links
     login           cognito │   Stack     storefront-staging · update complete · changed 2h ago
   ● storefront        stack │   Database  storefront-db-staging
     secrets               2 │   :stacks, :databases, and :secrets list them all.
                             │
  PRODUCTION                 │ Deploys
   ● api                 ecs │   ● now  storefront-staging-api:55  completed  1/1 tasks  started 2h ago
   ● web          app runner │
     db                  rds │ Containers
     acme-images          s3 │   NAME  ESSENTIAL  PORTS  IMAGE
     login           cognito │   app   yes        8080   ecr:storefront-staging-api:298c84d
   ● storefront        stack │
     secrets               1 │ Roles
                             │   Task role       storefront-staging-api-task
  [ ] move                   │   Execution role  storefront-staging-api-execution
                             │
                             │ Recent events
                             │   15m   has reached a steady state.
                             │   2h    has reached a steady state.
                             │
                             │ Logs
                             │   /ecs/storefront-staging-api  (container app)
                             │   Press l to read them.
                             │
                             │ Command behind this
                             │   Run these to read the same data yourself. Binnacle never runs them.
                             │     $ aws ecs describe-services --cluster acme-main --services
                             │       storefront-staging-api --profile acme-main
                             │     $ aws ecs describe-task-definition --task-definition
                             │       storefront-staging-api:55 --profile acme-main
                             │
                             │ w watch · v keys · e envs · h changes · t tasks · l logs · d diff · ? help
```

## Keys

<!-- keys: Service -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | scroll (g G: top, bottom) |
| `v` | check secret keys: is every key it asks for there? (asks first) |
| `e` | see this app in every environment, one column each |
| `w` | watch its deploy: new tasks, health checks, old ones stopping (ECS) |
| `t` | see its tasks: running, starting, and why recent ones stopped (ECS) |
| `h` | who changed this service: its CloudTrail write actions |
| `[` `]` `enter` | move in the product's column (on the left); enter: its list |
| `l` | read this service's logs |
| `d` | compare its settings with another service |
| `c` | copy the commands under "Command behind this" |
| `r` | read the service again from AWS |
| `esc` | back to where you opened it: Home, a list, Risks, or another service |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

### The service

The first line is its name, its [state mark](../reference/glossary.md#service-states), and its
state in a word: `ok`, `deploying`, `degraded`, `failed`, or `paused`. The second line says where
it runs: `ECS` and its cluster, with tasks running of tasks wanted, or `App Runner`; then its CPU
and memory.

### Secret keys

How many of its settings come from secrets, and from how many secrets: `3 settings from 2
secrets`. Their values are not read. Press `v` to check that every key each setting asks for is
really in its secret (the Wiring check, for one service):

```text
  Secret keys
    ✘ NEW_FEATURE_KEY  key not in ledger/staging → no new task will start
      3 of 4 keys found (read 1 secret; values are never shown)
```

- `✘ NAME key not in SECRET`: the setting names a key the secret does not have. ECS cannot start a
  new task without it; for App Runner, the next deploy fails.
- `? NAME cannot read SECRET`: the read was refused or failed, with AWS's reason.
- `✔ all N keys found`: every key is there. The `✔` shows only then.

`v` lists the secrets it will read, says what AWS bills for that, and waits for `y`. Values are
turned into fingerprints in memory and dropped; nothing is shown or kept. See
[the Wiring check](wiring-check.md).

### Links

- **Stack:** the CloudFormation stack that made the service, its status, and when it last
  changed. `none` means it was not made with CloudFormation. When the stack failed or rolled
  back, a `Why:` line gives AWS's reason.
- **Database:** databases named by an address in the service's plain settings. `none named in
  plain settings (a secret may hold it)` means its address, if any, is in a secret. The product
  column can still show a `db` for the product: it finds links in more ways (see below).

### Deploys (ECS)

One line per deploy ECS reports, newest first: `now` is the one ECS is moving to, `old` an earlier
one still running.

```text
  Deploys
    ◐ now  ledger-api:18  in progress  0/1 tasks  started 3m ago
        ECS deployment in progress.
    ● old  ledger-api:17  completed  1/1 tasks  started 26h ago
```

Each line: a mark, the task definition (`ledger-api:18`), the rollout state, tasks running of
wanted, and when it started. Until a deploy completes, AWS's reason shows under it. A service
without ECS's deployment circuit breaker reports no rollout state, so its deploys show `○ ...
unknown`. Press `w` to follow a deploy as it goes: [Deploy watch](deploy-watch.md).

### Containers, Roles, Recent events (ECS)

- **Containers:** each container's name, whether it is essential (`yes`, or `no (sidecar)`), its
  ports, and its image, shortened to `ecr:repository:tag`.
- **Roles:** the task role (what the app may do in AWS) and the execution role (what ECS uses to
  pull the image and read secrets). `–` when none.
- **Recent events:** ECS's own messages, newest first, with how long ago.

### Service (App Runner)

App Runner services show a **Service** section instead: the URL, the health check, the source
image, the instance role, and when it last changed.

### Logs

The CloudWatch log groups the service writes to, and the container of each. `Binnacle cannot
tell where this service writes its logs` means its containers do not use the `awslogs` log driver,
or FireLens sending to CloudWatch.

### Command behind this

The AWS CLI commands that read the same data. Binnacle shows them and never runs them. `c` copies
them.

### Times

Ages like `started 2h ago` count from when the service was read, not from now. They move when you
press `r`.

## The product column

The column on the left is the open service's product: everything Binnacle found that belongs to
it, by environment. It shows on windows 100 columns wide or more, when the product has more than
one thing.

| Part | Means |
| --- | --- |
| `/ storefront` | the product's name |
| `STAGING`, `PRODUCTION` | an environment, in its colour; `NO ENV` when none says where |
| `›` | the row the highlight is on |
| bold label | the open service |
| a mark | a service's or stack's state, as on Home |
| right column | what it is: `ecs`, `app runner`, `rds`, `s3`, `cognito`, `amplify`, `stack`; on the `secrets` row, how many secrets that environment's services read |

Rows go services, then databases, then logins, files, and websites, then stacks, then secrets.
A label is the thing's part (`api`, `db`) or its name without the product and environment words,
so `acme-storefront-images` shows as `acme-images`.

**`[` and `]` move the highlight**, going round at the ends. The right side follows it:

- **a service** opens at once, in place of this one;
- **a database** shows its engine, status, size, Multi-AZ, encryption, whether it is public, its
  address, and which services use it, and how that is known;
- **a stack** shows its status, when it was made and changed, and why it failed if it did;
- **a login, files, or website** (a Cognito user pool, an S3 bucket, an Amplify branch) shows what
  was read with the list, and how it was found to be the product's;
- **`db?`** says which services read a database address from a secret, and why Binnacle could not
  link a database (see [the glossary](../reference/glossary.md#marks));
- **secrets** lists each secret the environment's services read, by name, which service reads it,
  and which keys. A secret from another environment is marked, like `production's secret`, and
  one from another account says `from account ...`: both are often mistakes.

**`enter` opens that row's list**, with the row picked: `:databases`, `:stacks`, or `:secrets`
(filtered to the services of this product and environment). `esc` there comes back here. Logins,
files, websites, and `db?` have no list of their own; their details are on the right side.

While a row other than the open service shows on the right, `esc` goes back to the service, and
keys for the service (`l`, `d`, `v`, ...) wait until you do.

On a window narrower than 100 columns, the product is one line at the top instead:

```text
  storefront · STAGING api ›[web] db · PRODUCTION api web db  [ ] move
```

`[name]` is the open service and `›` the highlight. The line shows only services and databases,
so `[` `]` move through those only.

## AWS calls

| Call | When | Cost | Asks first |
| --- | --- | --- | --- |
| `ecs:DescribeServices`, `ecs:DescribeTaskDefinition` | ECS: on open and on `r` | free | no |
| `apprunner:DescribeService` | App Runner: on open and on `r` | free | no |
| `cloudformation:DescribeStackResources`, `cloudformation:DescribeStacks` | the stack that made it: on open and on `r` | free | no |
| the background reads for the product column: databases, stacks, exports, user pools, Amplify, S3 buckets | once per profile and region, and on `r` | free, except `s3:ListBuckets` (about $0.000005 a call) | no; `buckets: false` turns the bucket list off |
| `secretsmanager:GetSecretValue`, `ssm:GetParameter` | `v`, one call per secret listed | Secrets Manager about $0.05 per 10,000 | yes |
| `secretsmanager:ListSecrets` | `enter` on a `secrets` row opens `:secrets` | about $0.05 per 10,000 | yes, once per profile and region |

Answers are kept for 10 seconds, so going back and forth is quick; `r` skips that and asks AWS
again. Every call and the IAM policy for it: [Permissions and costs](../permissions.md).

## Good to know

!!! tip "There is no list of settings here"

    To see a service's settings, press `d` (compare with another service) or `e` (the same app in
    every environment). Both line up every setting, with secret values hidden.

!!! note "The bottom line drops keys on a narrow window"

    `c copy`, `r refresh`, and `esc back` are the first to go. `?` always lists every key.

## Questions

### Why does `esc` not go back to the service I started from?

Moving with `[` `]` replaces the open service instead of stacking a new one, so `esc` goes back
to the screen you first opened a service from. Opening a service from a list or from Risks does
stack: `esc` there comes back to the service you were on.

### Why does Links say no database, when the column shows `db`?

Links only looks at plain settings. The column also links a database by its own RDS secret, a
stack that made both, a stack export, or the stack that made the service's secret. Highlight the
`db` row to see which services use it and how each link was found.

### Why do `w` and `t` do nothing on this service?

They are for ECS. App Runner does not show its instances, and Deploy watch reads ECS deploys.

### Why does `v` say a key is missing when the service runs fine?

The running tasks started before the key was removed or renamed. ECS reads secrets when a task
starts, so the next task to start, in a deploy or a restart, will fail.

### What does the number next to `secrets` mean?

How many different secrets that environment's services of the product read. Highlight the row to
see their names and keys.
