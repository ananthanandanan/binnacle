# Who changed what

See who changed what in the account, newest first: deploys, settings, secrets, and the rest, from
CloudTrail's event history.

## Get here and back

- `:` then `changes`, from any screen: every change in the account.
- `h` on the [Service screen](service.md): only the changes to that service.
- `enter` on a row shows the full event; `esc` or `enter` goes back to the list.
- `esc` on the list clears the filter first. Then it goes back to where you opened it: Home, the
  Service screen, a list, Risks, or How services are sorted.

## What it looks like

`:changes` in `acme-dev`, on the row of a changed secret:

```text
  Who changed what · 8

    WHEN  WHO         ACTION                  RESOURCE
    4m    maya.chen   UpdateService           ledger-api
    6m    maya.chen   RegisterTaskDefinition  ledger-api:18
    25m   ci-deploy   UpdateService           storefront-api
    26m   AWS (ecs)   RegisterTargets         storefront-api-dev
    2h    ci-deploy   StartDeployment         storefront-web
  › 3h    sam.okafor  PutSecretValue          storefront/dev ⚑ 2 services
    5h    sam.okafor  PutParameter            /acme/dev/feature-flags
    26h   priya.n     ✘ UpdateService         helpdesk-api

  sam.okafor@acme.example · 3h ago · secretsmanager · eu-west-1 · role AWSReservedSSO_Admin_9c1d
  ⚑ Shared secret: used by storefront-api, storefront-web. Check each of them.
  More to read: ↓ at the end, or n, reads the next page.
  New events take 5 to 15 minutes to show · this region and global (IAM) events only · the last 90
  days
  $ aws cloudtrail lookup-events --lookup-attributes AttributeKey=ReadOnly,AttributeValue=false -…

  enter full event · n more · / filter · c copy command · r refresh · esc back · ? help · q quit
```

`enter` on that row:

```text
  PutSecretValue · secretsmanager.amazonaws.com · worked

  When      2026-12-11 17:11:05 UTC (3h ago)
  Who       sam.okafor@acme.example · login
  Role      AWSReservedSSO_Admin_9c1d
  Region    eu-west-1
  Resource  arn:aws:secretsmanager:eu-west-1:123456789012:secret:storefront/dev-Dv1a2B · AWS::
            SecretsManager::Secret
  Secret    ⚑ Shared secret: used by storefront-api, storefront-web. Check each of them.
  Event ID  demo-dev-5

  Request fields · names only; values are hidden
    clientRequestToken ·····
    secretId ·····

  Command behind this (prints the whole event, values included):
    $ aws cloudtrail lookup-events --lookup-attributes AttributeKey=EventId,AttributeValue=demo-
    dev-5 --profile acme-dev

  c copy command · esc back to the list · q quit
```

## Keys

<!-- keys: Who changed what -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move; ↓ on the last row reads the next page |
| `g` `G` | first, last row read |
| `n` | read the next page |
| `/` | filter: show only changes with this text (in the pages read) |
| `enter` | see the change in full (request field names only, no values) |
| `c` | copy the AWS CLI command that reads this list |
| `r` | read the newest changes again from AWS |
| `esc` | clear the filter, or go back |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

### The list

Only **write actions**: calls that created, changed, or deleted something. Reads are left out.

| Column | Means |
| --- | --- |
| WHEN | how long ago: `4m`, `3h`, `14d` |
| WHO | who did it: an SSO login or a role's session name (without its `@domain`), an IAM user, `root`, or `AWS (ecs)` when AWS itself acted. `via cloudformation` is added when they did it through another AWS service. |
| ACTION | the API call, like `UpdateService` or `PutSecretValue` |
| RESOURCE | what it touched, shortened: a service, task definition, secret, or parameter |

Marks in the list:

- **`✘` and red** before an action: the call failed. The full event says why.
- **Red actions**, on a profile that holds more than one environment: the change was to something
  in production, by its name. The title then says `red: production`. On a profile that is all
  production, the title says `production` and actions stay plain, so failed ones stand out.
- **`⚑ 2 services`** after a secret: more than one service on Home reads this secret. A change to
  it reaches all of them. The line under the list names them.

Under the list: the picked change in one line (who in full, how long ago, the AWS service, the
region, and the role), then where paging stands, and the command that reads the list.

### Pages

CloudTrail gives 50 events a page. `↓` on the last row, or `n`, reads the next page and adds it.
`More to read` means there are more; `That is all CloudTrail has.` means you reached the end. The
filter (`/`) looks only in the pages read so far: it matches who, the action, the AWS service, and
the resource, never a request.

With `h` (one service), Binnacle asks CloudTrail for events about that resource name and drops the
reads itself, so a page may hold fewer than 50 changes, or none, with more to come.

### The full event

| Line | Means |
| --- | --- |
| the first line | the action, the AWS service called, and `worked` or `failed:` with AWS's error |
| When | the time in UTC, and how long ago |
| Who | the caller, and what kind: login, IAM user, root, or AWS service |
| Role, Through | the role they used, and the AWS service they went through, if any |
| Resource | everything the event touched, in full, with its type |
| Secret | for a secret: the services on Home that read it |
| Request fields | the names of the fields sent, never their values |

## AWS calls

| Call | When | Cost | Asks first |
| --- | --- | --- | --- |
| `cloudtrail:LookupEvents` | on open, on `r`, and once per page with `n` or `↓` | free | no |

CloudTrail allows about 2 of these calls a second, so Binnacle reads one page at a time, only when
you ask. See [Permissions and costs](../permissions.md).

## Good to know

!!! note "What CloudTrail's event history covers"

    New events take 5 to 15 minutes to show. It keeps the last 90 days, for the profile's region,
    plus global events like IAM. A change made in another region is not here: switch with `:`
    then `region`.

!!! warning "The copied command prints values"

    Binnacle shows only the request's field names, since a request can hold settings and secrets.
    The command `c` copies in the full event asks AWS for the whole event, values included. Run it
    with care.

## Questions

### Why don't I see a change I made a minute ago?

CloudTrail takes 5 to 15 minutes to add it. Press `r` later.

### Why is `h` missing a change to my service?

`h` asks CloudTrail for events that name the service's resource name. A change recorded under
another name, like a task definition or a secret the service reads, does not show there. Use
`:changes` and `/` to filter.

### Who is `AWS (ecs)`?

AWS itself, acting for you: ECS registering new tasks with the load balancer during a deploy, for
example.

### Why are some actions red?

They changed something in production, on a profile that also holds other environments. Production
is told apart by the resource's name, as on Home.

### Can I see what a change set a setting to?

Not in Binnacle: it never shows request values. The copied command for the full event prints them,
if you need them.
