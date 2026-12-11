# Products and environments

How Binnacle sorts every service and database into a product, an environment, and a part, and
why production always wins.

AWS has no idea that `storefront-staging-api` and `storefront-prod-api` are the same app in two
places. Binnacle works it out, so it can show each product in each environment, mark production in
red, and line up the same app across environments.

## Three answers for each thing

For each service and database, Binnacle finds three things:

| Answer | Example for `storefront-staging-api` |
| --- | --- |
| **Product**: what it belongs to | `storefront` |
| **Environment**: where it runs | `staging` |
| **Part**: what it is within the product | `api` |

A database gets the same answers from its own name and tags, like `storefront-db-staging`. In a
service's product column, a linked database whose name and tags give no environment is shown under
the environment of the service that uses it.

## Where the answers come from

Binnacle asks these sources in order, and the first one that says something wins:

1. **Your config file**, when one of its rules matches (`.binnacle.yaml`).
2. **AWS tags**: `Environment`, `Application`, and `Component`, and a few common others.
3. **Words in the name**: `prod`, `staging`, `dev`, `qa`, and so on; `api`, `web`, `worker` for
   the part.
4. **The ECS cluster's name**, for the environment only: `storefront-api` in cluster
   `shop-production` is in production.
5. **The profile's name**, for the environment only: everything read with `acme-staging` that says
   nothing else is in staging.

When none of these gives an environment, two defaults follow:

6. **`unmarked:`** in your config file, if you set it.
7. **A guess**: a plain name like `ledger-web` next to `ledger-web-staging` is guessed to be
   production, because many teams add `-staging` to staging's names and leave production's plain.
   `guess: false` turns this off.

The product is what is left of the name once the environment and part words are taken out:
`storefront-prod-api` is product `storefront`, part `api`. A tag or a config rule can name it
instead. The [config page](../config.md) lists every word Binnacle knows, every tag key it reads,
and the keys to change them.

## Production always wins

If **any** source says production, the thing is production, even when an earlier source says
something else. A service named `storefront-prod-api` with a wrong `Environment=staging` tag is
production, and `:groups` says why: `name (says production)`.

This is on purpose. Showing a staging service in red by mistake costs a second look. Showing a
production service as staging could make someone treat it carelessly. Binnacle only ever makes the
first mistake.

The guess follows the same idea: a plain name with a `-staging` twin is guessed to be production,
not left blank, because the safe mistake is the red one.

## When nothing says

A service that still has no environment gets none. It is not hidden:

- Home's grid shows it in a `NO ENV` column.
- The top bar adds a grey `?` badge, so a bar that says `STAGING` alone never hides services it
  could not place.
- `:groups` shows `–` in its `ENV FROM` column.

To place it, tag it, rename it, or add a rule to your [config file](../config.md).

## Where you see it

The same sorting is behind every screen that talks about products or environments:

| Where | What it uses |
| --- | --- |
| Top bar badges | every environment on Home; on a service's own screens, only its environment |
| [Home's grid](../screens/home.md) | a row for each product, a column for each environment |
| The product column on the [Service screen](../screens/service.md) | the product's other services, databases, stacks, logins, files, and sites, by environment |
| [How services are sorted](../screens/groups.md) (`:groups`) | each service's answers, and where each came from |
| [Who changed what](../screens/who-changed-what.md) | production changes in red, on a profile that also holds other environments |
| [Risks](../screens/risks-and-cost.md) | rules for production only, like a production database in one zone |
| [Every environment](../screens/every-environment.md) (`e`) and Logs `t` | the same app in other environments: the same product and part |

Because `e` and Logs `t` use the same sorting, your own words count there too. With `live` set as
an environment in your config, `storefront-live-api` is the same app as `storefront-staging-api`.

## Each profile is sorted on its own

Binnacle sorts what one profile and region hold. The profile's name is one of the sources, so the
same service name can land in different environments when read with different profiles: that is
how one account per environment works. The guess also looks only at what this profile holds.

Your config file applies to every profile. A rule like `profiles: [acme-live]` under an
environment places everything in that profile.

## When to add a config file

Most setups need none. Add one only when `:groups` shows something in the wrong place, and the
better fix, a tag in AWS, is not possible. The [config page](../config.md) has seven common
scenarios, each with the few lines it needs.

The file is read when Binnacle starts, so quit and start it again after changing it.

## See also

- [The config file](../config.md): every key, word, and tag, with examples.
- [How services are sorted](../screens/groups.md): the `:groups` screen.
- [Glossary: environment badges](../reference/glossary.md#environment-badges).
- [A service is in the wrong environment](../guides/wrong-environment.md).
