# Why is this service in the wrong environment?

Use this when Home shows a service under the wrong environment, under the wrong product, or under
NO ENV, or the top bar shows a grey `?` badge.

Binnacle sorts each service into a product, an environment, and a part, from tags, names, and the
profile. The example is the demo profile `acme-main`, which holds staging and production.

## 1. See how each service was sorted with `:groups`

Press `:`, type `groups`, and press `enter`:

```text
  How services are sorted
  No .binnacle.yaml: sorted by AWS tags, then names.

    SERVICE                  PRODUCT     ENV         PART    ENV FROM
  › helpdesk-api-production  helpdesk    production  api     name
    ledger-worker            ledger      production  worker  tag Environment
    ledger-web               ledger      production  web     guess, see below
    ledger-web-staging       ledger      staging     web     name
    reports                  reports     –           –       –
```

**ENV FROM** says where each environment came from: `config`, `tag Environment`, `name`,
`cluster`, `profile`, `config unmarked`, or `guess`. The top line says which config file is used.

## 2. Read the line for the row you are on

Move to a service. The line below the table says where its product, environment, and part each
came from, and how to change it:

```text
  ledger-web · product from name · environment from guess (ledger-web-staging is staging) · part from name
  A guess: the same product is in staging, and production names are often plain. To be sure, tag it
  Environment=production, or set unmarked: production in .binnacle.yaml. If plain names are not production
  for you, set guess: false.
```

`enter` opens the service. `esc` goes back to where you came from.

## 3. Fix it with a tag

A tag in AWS fixes it for everyone, with no file to share. Binnacle reads these tag keys:

- environment: `Environment`, `Env`, `Stage`
- product: `Application`, `App`, `Project`, `Product`
- part: `Component`, `Role`, `Tier`

`ledger-worker` above is sorted by its `Environment` tag. If your team uses other keys, list them
under `tags:` in `.binnacle.yaml`.

An Amplify website is a special case. Amplify sets the **Stage** of each app's production branch to
Production by itself, so Binnacle counts that Stage only when the name, tags, and config give no
environment. A site from an app named `storefront-staging` is in staging, even when its branch is
marked Production. To put it in production, tag it `Environment=production`.

## 4. Or fix it in `.binnacle.yaml`

Put the file next to your team's code, or in your home folder. For example, a team that calls
production **live**, and tags its resources `deploy-env = live` instead of `Environment = live`:

```yaml
environments:
  - name: live          # an environment called live
    production: true    # it is production: shown in red
    words: [prod]       # a name with prod in it means live too
tags:
  environment: [deploy-env]   # the tag called deploy-env holds the environment
```

`deploy-env` is an example: put your own tag's name there. You need the `tags:` line only when the
tag is not called `Environment`, `Env`, or `Stage`. With this file, `storefront-live-api` and
`storefront-prod-api` both sort into **live**, in red.

Run `binnacle` again, then check with `:groups`. A key Binnacle does not know is an error, so a
typo never passes silently. Every key and scenario is in the [config file](../config.md) page.

## If it says `guess`

A plain name like `ledger-web`, whose product also has a staging name, is guessed to be production.
Guessing production is the safe mistake: shown red when it need not be. To make it sure, tag it.
If plain names are dev or sandbox copies for you, set:

```yaml
guess: false
```

Those then show under NO ENV, unless something else places them.

## If it is under NO ENV

Nothing said where it runs: no tag, no environment word in its name or cluster, and a profile
name like `acme-main` with no word either. Home's top bar then adds a grey `?`. Tag it, or, when
every plain name is production for you, set:

```yaml
unmarked: production
```

`unmarked` takes an environment you list, or a usual word like `production`, `staging`, or `dev`.

## If a tag says staging but it shows production

Production always wins: if any source says production, it is production. `storefront-prod-api`
with a wrong `Environment=staging` tag shows as production, and `:groups` says why. Fix the tag or
the name.

## If two services should be one product

A product is what is left of a name once the environment and part words are taken out, so
`storefront-api` and `shop-web` are two products, `storefront` and `shop`. To make them one, name the product and list the other word for it:

```yaml
products:
  - name: storefront
    words: [shop]       # shop-web is part of storefront too
```

See [the keys](../config.md#the-keys).

## See also

- [Groups](../screens/groups.md), [Config file](../config.md),
  [how Binnacle sorts with no config](../config.md#how-binnacle-sorts-with-no-config)
- [Products and environments](../concepts/products-and-environments.md)
- [Environment badges](../reference/glossary.md#environment-badges)
