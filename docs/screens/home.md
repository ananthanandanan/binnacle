# Home

Every ECS and App Runner service the profile can see, how each one is doing, and what needs a
look.

## Get here and back

- Pick a profile in the picker, or start with `--profile NAME` or `AWS_PROFILE`.
- From anywhere: `:` then `home`.
- `esc` on a screen you opened from Home comes back here.
- `esc` on Home clears the filter if there is one, else goes back to the profile picker.
- `q` quits.

Home has two views of the same services:

- **The list**: a row for each service. It is what you see when the profile holds one
  environment.
- **The grid**: a row for each product, a column for each environment. It is what you see when the
  profile holds more than one environment, like staging and production in one account.

`tab` switches between them.

## What it looks like

The list, on profile `acme-dev`:

```text
 binnacle DEMO (made-up data) · profile acme-dev · account 123456789012 · region eu-west-1      DEV
  Services (4)
                SERVICE         WHERE         TASKS  DEPLOYED  VERSION
  › ▲ degraded  helpdesk-api    ECS acme-dev  1/2    5h ago    3e23a0e
    ✘ failed    ledger-api      ECS acme-dev  0/1    40m ago   e3c9aa1
    ● ok        storefront-api  ECS acme-dev  1/1    20m ago   b3168ad
    ● ok        storefront-web  App Runner    –      3h ago    af31a29
  Needs attention
  ▲ helpdesk-api: 1 of 2 tasks running
  ✘ ledger-api: last deploy failed
  logged in as arn:aws:sts::123456789012:assumed-role/ReadOnly/demo-user
  ↑↓ move · / filter · enter open · r refresh · esc profiles · ? help · q quit
```

The grid, on profile `acme-main`, which holds staging and production:

```text
 binnacle DEMO (made-up data) · profile acme-main · account 456789012345 · region eu-west-1              STAGING   PRODUCTION   ?
  Products (4) · read at 20:09:28
    PRODUCT     ▸ STAGING                                     PRODUCTION                            NO ENV
  › helpdesk    ▸ ◐ api 0/1 ● db +3        049b154 deploying  ● api 2/2 ● db +3        7d8242f 14d  –
    ledger        ● web ● db               974fe00 5h         ● worker 1/1 ● web ● db  af5d7e6 3d   –
    reports       –                                           –                                     ○ app db?  ed0cc12 30d
    storefront    ● api 1/1 ● web ● db +2  298c84d 2h         ● api 2/2 ● web ● db +2  576f4c4 11d  –
  Needs attention
  ◐ helpdesk-api-staging: deploy running (3m)
  ○ reports: paused
  ▲ helpdesk-db-staging: not encrypted at rest
    2 more on :risks
  ↑↓ product · ←→ environment · enter open · tab list · / filter · r refresh · esc profiles · ? help · q quit
```

## Keys

<!-- keys: Home -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move (g G: first, last) |
| `←` `→` `h` `l` `e` | on the grid: the environment before, after (e: the next one) |
| `tab` | switch between the products grid and the service list |
| `/` | filter: show only services with this text |
| `enter` | open the service |
| `r` | read the account, services, databases, and stacks again from AWS |
| `esc` | clear the filter, or pick another profile |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

### The top bar

The profile, its account, and the region, on every screen. Then a badge for each environment
Home holds, like `STAGING` and `PRODUCTION`, and a grey `?` when some services say no
environment. See [environment badges](../reference/glossary.md#environment-badges).

### The list

| Column | Means |
| --- | --- |
| (first) | the service's [state](../reference/glossary.md#service-states): a mark and a word, `ok`, `deploying`, `degraded`, `failed`, or `paused` |
| `SERVICE` | the service's name |
| `WHERE` | `ECS` and its cluster, or `App Runner` |
| `TASKS` | tasks running, of tasks wanted. `–` for App Runner, which does not report tasks. |
| `DEPLOYED` | how long ago the newest deploy started, like `40m ago` |
| `VERSION` | the image tag, which is often the commit it was built from; `latest` when the image has no tag; or the ECS task definition, like `ledger-api:19` |

The title says how many services there are: `Services (4)`, or `Services (1 of 4)` while a filter
is on. When the rows do not fit, `rows 1–20 of 35` shows under them. A table too wide for the
window cuts VERSION first, then SERVICE, then WHERE, with `…`.

`/` filters by the text in the name, the cluster, the kind (`App Runner`), and the state word, so
`/deploying` shows only the services deploying now.

Under the table:

- **Needs attention**: services that are failed, degraded, or deploying, then the paused ones,
  each with its own [mark](../reference/glossary.md#marks).
- **Could not read ...**: part of the account could not be read, often a missing permission. The
  rest of Home still shows.
- **This profile has no region set, so this is us-east-1.**: the profile names no region, and
  neither does `AWS_REGION`.
- **logged in as ...**: the role or user AWS sees, from `sts:GetCallerIdentity`.

### The grid

A row for each product, and two columns for each environment: its parts, then its version.

```text
    PRODUCT     ▸ STAGING                                     PRODUCTION
  › helpdesk    ▸ ◐ api 0/1 ● db +3        049b154 deploying  ● api 2/2 ● db +3        7d8242f 14d
```

| Shown | Means |
| --- | --- |
| `▸ STAGING` | the environment column you are on. `←` `→` (or `h` `l`) move between columns, and `enter` opens this cell. |
| `›` and `▸` on a row | the product row you are on, and its cell in this column |
| `◐ api 0/1` | a service, with its state mark, its part, and tasks running of wanted (ECS only) |
| `app` | a service whose name is the product's name with nothing left over, like `reports` |
| `● db` | a database: `●` available, `○` stopped, `◐` starting or changing |
| `db?` | a service here reads a database address from a secret, but no database is linked to it. Not an error: see [db?](../reference/glossary.md#marks). |
| `files` `login` `site` | an S3 bucket, a Cognito user pool, an Amplify site of this product here; `files×2` when there are two |
| `+3` | three of those, counted instead of named, when the grid would not fit otherwise |
| `–` | the product has nothing in this environment |
| `049b154 deploying` | a deploy is under way here, and its version |
| `7d8242f 14d` | the newest version here, and how long ago it went out |
| `NO ENV` | a column for services nothing places in an environment (see [How services are sorted](groups.md)) |

Products are sorted by name, and environments from dev to production, unless your
[config file](../config.md) lists them in another order. A database joins the cell of the product
whose services use it; otherwise the product whose name it carries.

When the window is too narrow for every environment, the grid shows as many as fit around the
one you are on, and says `1 of 3 environments shown: ←→ for the others.` When there are more
products than rows, the last line says `… more products: tab shows the list`.

**Needs attention** on the grid also lists up to three risks from the databases and stacks read in
the background (`▲` amber, or red for a high risk), then `N more on :risks`, and this month's cost
with a grey `$`, if you read it on [Risks and cost](risks-and-cost.md). With nothing to show, it
says `Nothing needs attention.` On a window 120 columns or wider, it sits beside the grid when
every environment still fits.

### Loading and errors

| Shown | Means |
| --- | --- |
| `Looking up the account…` | asking AWS who you are (`sts:GetCallerIdentity`) |
| `Reading services…` | listing the services |
| an error, a fix, and `Details:` | the login failed. Run the fix in another terminal, then `r`. See [First run](../start/first-run.md#log-in). |
| `Something went wrong.` and AWS's text | any other error, like a missing permission |

## AWS calls

| Call | Cost | Asks first |
| --- | --- | --- |
| `sts:GetCallerIdentity` | free, needs no permission | no |
| `ecs:ListClusters`, `ecs:ListServices`, `ecs:DescribeServices`, `ecs:DescribeTaskDefinition` | free | no |
| `apprunner:ListServices`, `apprunner:DescribeService`, `apprunner:ListTagsForResource` | free | no |
| In the background: `rds:DescribeDBInstances`, `rds:DescribeDBClusters`, `cloudformation:DescribeStacks`, `cloudformation:ListExports`, `cloudformation:ListImports`, `cloudformation:ListStackResources`, `cognito-idp:ListUserPools`, `amplify:ListApps`, `amplify:ListBranches` | free | no |
| In the background: `s3:ListBuckets` | about $0.000005 a call | no; `buckets: false` in the [config file](../config.md) turns it off |

The service list runs when Home opens and on `r`. The background reads run once per profile and
region, and again on `r`. See [Permissions and costs](../permissions.md).

## Good to know

!!! tip "`tab` is remembered"

    Once you press `tab`, Home keeps your choice of list or grid, for every profile, until you
    press `tab` again. Without it, Home picks the grid when a profile holds more than one
    environment.

!!! note "Traps on the grid"

    - `enter` opens the **first** service of the cell. To open another one, like `web` next to
      `api`, use the list (`tab`), the palette (`:`), or `[` `]` on the Service screen.
    - `/` leaves the grid to filter the list. After `esc` clears the filter, Home stays on the
      list until the next `r` or profile switch.
    - `←` stops at the first environment; `→` and `e` wrap round to the first again.
    - Risks show in Needs attention on the grid only. On the list, see `:risks`.

## Questions

### Why does the top bar say STAGING and PRODUCTION at once?

The profile holds both, in one account. Home shows every environment it holds. A service's own
screens show only that service's environment.

### Why is a service under NO ENV?

Nothing says where it runs: no tag, no environment word in its name, its cluster's, or the
profile's. `:groups` shows how each service was sorted, and [the config file](../config.md) can
place it.

### Does `r` read everything again?

Yes: the account, the services, and the background reads (databases, stacks, logins, files, and
sites), skipping anything kept. Without `r`, Home keeps answers for 10 seconds, so going back and
forth is quick, and the background reads until you press `r`.

### Why do I see a database in the grid but not in the list?

The list shows services only. Databases join the grid's cells; `:databases` lists them all.

### What does `+3` mean in a cell?

Three logins, files, or sites, counted to save room. A wider window names them.
