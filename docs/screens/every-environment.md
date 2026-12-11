# Every environment

See one app's settings in every environment at once, one column each, so the odd one out stands
out.

## Get here and back

- `e` on the [Service screen](service.md).
- `esc` goes back to the Service screen.

## What it looks like

`e` on `storefront-staging-api` in `acme-main`:

```text
  storefront-staging-api in every environment
  5 services · 14 settings · 7 need a look · hide same: on
  could not read acme-sandbox (demo: no services for profile acme-sandbox)

    NAME                  acme-dev      acme-staging  acme-prod     staging       prod
  › APP_ENV               A             B             C             B             C
    DATABASE_URL          A             B             C             B             C
    FEATURE_NEW_CHECKOUT  A             A             B             A             B
    LEDGER_API_URL        A             B             C             B             C
    LOG_LEVEL             A             B             B             B             B
    SENTRY_DSN            A             B             C             B             C
    WEBHOOK_SECRET        A             B             B             B             B
    CDN_URL               –             –             A             –             A
    DB_PASSWORD           secret        secret        secret        secret        secret
    DEBUG_TOOLBAR         –             A             –             A             –
    LEDGER_SHARED_SECRET  secret        secret        secret        secret        secret
    MAPS_API_KEY          secret        secret        secret        secret        secret
    SEED_DATA             A             –             –             –             –

  APP_ENV
    acme-dev      A       dev
    acme-staging  B       staging
    acme-prod     C       prod
    staging       B       staging
    prod          C       prod

  ←→ columns · v values · h hide same · r refresh · esc back · ? help · q quit
```

## Keys

<!-- keys: Every environment -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move between settings |
| `←` `→` | show other columns, when they do not all fit |
| `v` | check values: read the secrets and compare them (asks first) |
| `h` | hide or show settings that are the same everywhere |
| `r` | read every profile again from AWS |
| `esc` | back to the Service screen |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

### Which services are columns

Binnacle reads the services of **every profile** in the picker, five at a time, and keeps the ones
that are the same app as the service you opened: the same **product and part**, sorted the way
Home sorts them, from your [config file](../config.md), tags, and names (see
[How services are sorted](groups.md)). So `storefront-api`, `storefront-staging-api`, and
`storefront-prod-api` are one app, part `api` of product `storefront`. With `live` set as an
environment in your config, so is `storefront-live-api`.

Columns follow the picker's order of profiles, and within one profile, dev first. Each column's
title is as short as tells them apart: the environment the service itself states, by its name, a
tag, or a config rule (`staging`), else the profile (`acme-dev`), else both.

Under the header, a grey line names the profiles with no column, and why: `not in acme-x` when it
has no such service, or `could not read acme-x (...)` when reading it failed, like an expired
login.

### The letters

Each row is one setting. Each cell is a letter: **equal values share a letter**. `A` is the first
value seen, `B` the next other one, and so on. Values are never shown in the table, so you can
compare secrets and plain values alike.

| Cell | Means |
| --- | --- |
| `A` `B` `C` | the value, as a group: the same letter means the same value |
| a letter in amber | this value differs from the one most columns share |
| `–` | this service does not have the setting |
| `secret` | the value comes from a secret, not read yet. `v` reads it. |
| `✘ key` | after `v`: the secret does not have the key this setting asks for |
| `? error` | after `v`: the secret could not be read |

How to read a row:

- **`A B C`**, every value different: normal. Each environment has its own database address.
- **`A B B`**, one differs from values others share: **needs a look**. One environment may have
  been missed in a change. These rows come first, and the header counts them.
- **`A A A`**, the same everywhere: hidden while `hide same` is on (the default). `h` shows them.

### Under the table

The picked row in full: for each column, its letter and what is known. A plain value shows as
text, a value that looks secret as `hidden · fp 1da0`, a secret as `secret storefront/prod →
DB_PASSWORD`. After `v`, a secret also shows its fingerprint, `key missing` and what that does to
the service, or why it could not be read. At most six columns show at once: `←` `→` move the table
and this list together.

## AWS calls

| Call | When | Cost | Asks first |
| --- | --- | --- | --- |
| The Home calls (`ecs:ListClusters`, `ecs:ListServices`, `apprunner:ListServices`, and so on) | on `e`, for **every profile** in the picker | free | no |
| `ecs:DescribeServices`, `ecs:DescribeTaskDefinition`, or `apprunner:DescribeService` | for each service of the app found | free | no |
| `secretsmanager:GetSecretValue`, `ssm:GetParameter` | `v`, the [Wiring check](wiring-check.md) | Secrets Manager: about $0.05 per 10,000 | yes |

`r` reads everything again. Reading every profile may take up to 60 seconds. See
[Permissions and costs](../permissions.md).

## Good to know

!!! note "`e` reads every profile"

    `e` asks AWS with each profile in your `~/.aws/config`, not only the one you are on. A profile
    whose login has expired shows under `could not read`, and the rest still work. Profiles you
    want compared need the read permissions too.

!!! tip "One environment, twice"

    When the same environment shows in two columns, as `acme-staging` and `staging` above, a value
    that differs per environment reads `A B C B C`. That counts as "need a look", since `B` and `C`
    are shared. Compare the columns you care about, or use `d` for two services.

## Questions

### Why is a service missing from the columns?

It was sorted into another product or part. `shop-api` next to `storefront-api` are two products
unless your [config file](../config.md) says `shop` means `storefront`. `:groups` shows how each
service was sorted. Use `d` to compare any two services.

### Why does a column say `secret` and not a letter?

The value comes from a secret, and Binnacle has not read it. Press `v`: it asks first, then gives
each secret a letter like any other value.

### Do the letters mean the same thing on every row?

No. Letters are given row by row: `A` on one row and `A` on another are unrelated.

### Can I see the values?

Plain values show in the detail under the table. Secrets and values that look secret never show;
equal letters tell you they are the same.
