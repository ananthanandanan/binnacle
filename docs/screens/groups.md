# How services are sorted

`:groups` shows the product, environment, and part Binnacle gave each service on Home, and where
each answer came from. Open it when a service lands in the wrong place.

## Get here and back

- `:` then `groups`, from any screen but the picker.
- `enter` opens the service under the cursor.
- `esc` goes back to where you opened it: Home, a service, a list, Risks, or Who changed what.

## What it looks like

On profile `acme-main`, with the cursor on a guessed service:

```text
 DEMO · profile acme-main · account 456789012345 · region eu-west-1        STAGING   PRODUCTION   ?
  How services are sorted
  No .binnacle.yaml: sorted by AWS tags, then names.
    SERVICE                  PRODUCT     ENV         PART    ENV FROM
    helpdesk-api-production  helpdesk    production  api     name
    helpdesk-api-staging     helpdesk    staging     api     name
    ledger-worker            ledger      production  worker  tag Environment
    storefront-prod-api      storefront  production  api     name
    storefront-staging-api   storefront  staging     api     name
  › ledger-web               ledger      production  web     guess, see below
    ledger-web-staging       ledger      staging     web     name
    reports                  reports     –           –       –
    storefront-prod-web      storefront  production  web     name
    storefront-staging-web   storefront  staging     web     name
  ledger-web · product from name · environment from guess (ledger-web-staging is staging) · part
  from name
  A guess: the same product is in staging, and production names are often plain. To be sure, tag
  it Environment=production, or set unmarked: production in .binnacle.yaml. If plain names are not
  production for you, set guess: false.
  enter open service · esc back · ? help · q quit
```

## Keys

<!-- keys: How services are sorted -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move |
| `enter` | open the service |
| `esc` | back to where you opened it |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

The second line says where the rules come from: `No .binnacle.yaml: sorted by AWS tags, then
names.`, or the path of the config file in use.

| Column | Means |
| --- | --- |
| `SERVICE` | the service, in Home's order |
| `PRODUCT` | the product it belongs to |
| `ENV` | its environment, in its badge's colour; `–` for none |
| `PART` | its part, like `api` or `worker`; `–` when its name has no part word |
| `ENV FROM` | where the environment came from (below) |

`ENV FROM` says which source won:

| Shown | Means |
| --- | --- |
| `config` | a rule in your config file |
| `tag Environment` | an AWS tag, named as it is spelled on the service |
| `name` | a word in the service's name, like `staging` or `prod` |
| `cluster` | a word in its ECS cluster's name |
| `profile` | a word in the profile's name, or the profile's entry in your config file |
| `config unmarked` | nothing said, and `unmarked:` in your config file decided |
| `guess, see below` | nothing said, and a twin of the same product is in staging or dev, so it is guessed to be production |
| `–` | nothing said, and nothing decided |

These follow the order on [the config page](../config.md#how-binnacle-sorts-with-no-config).

Under the table, for the service under the cursor:

- **Where each answer came from**: `product from ...`, `environment from ...`, and `part from
  ...`. When a later source said production and won over an earlier one, it shows here as `(says
  production)`. A guess names the twin it was made from.
- **Tags**: the service's AWS tags, when it has any.
- **What to do if it is wrong**: tag it, or add a rule to `.binnacle.yaml`. For a guess, how to
  make it sure, or how to turn guessing off.

## AWS calls

None. `:groups` sorts the services Home already read. See [Permissions and costs](../permissions.md).

## Good to know

!!! tip "Production always wins"

    If any source says production, the service is production, even when an earlier source says
    otherwise. The line under the table shows it as `(says production)`. Showing something red by
    mistake is the safe mistake.

!!! note "Services only"

    `:groups` lists services. Databases, logins, files, and sites are sorted by the same rules,
    but they do not show here.

## Questions

### A service is in the wrong environment. What do I change?

The best fix is in AWS: tag it `Environment=staging` (or production, or dev). If you cannot tag,
add a rule to [the config file](../config.md). `:groups` then shows `tag Environment` or
`config` as the source.

### Why is a service called a guess?

Its name, tags, cluster, and profile say nothing, but the same product has a twin in staging or
dev, like `ledger-web` next to `ledger-web-staging`. Many teams leave production's names plain,
so Binnacle guesses production. To stop guessing, set `guess: false`.

### Why does a service have no environment at all?

Nothing says where it runs, and there is no twin to guess from. It shows under `NO ENV` on Home's
grid, and the top bar adds a grey `?` badge. Tag it, or set `unmarked:` in the config file.

### Does editing `.binnacle.yaml` take effect at once?

No. The file is read when Binnacle starts. Quit and start it again.
