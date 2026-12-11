# The `.binnacle.yaml` config file

Binnacle sorts each service and database into a **product** (Storefront), an **environment**
(staging), and a **part** (api). It uses this to:

- show environment badges in the top bar (production is always red),
- color a change or risk red when it is in production,
- list how everything was sorted, on the `:groups` screen.

Most setups need **no config file**. Use one only when Binnacle sorts something wrongly. To see
how things were sorted, and why, type `:groups`.

## Where Binnacle looks

1. The file named with `--config FILE`.
2. `.binnacle.yaml` in the folder you run `binnacle` from (put it next to your team's code).
3. `.binnacle.yaml` in your home folder.

It uses the first one it finds. With `--demo`, it reads a file only when you name one with
`--config`.

A key Binnacle does not know is an error, so a typo is never silently ignored:

```
binnacle: reading the config file: .binnacle.yaml: line 2: unknown key "nme" (see docs/config.md for the keys)
```

## How Binnacle sorts, with no config

It reads these, in this order, and uses the first that says something:

| Order | Source | Example |
| --- | --- | --- |
| 1 | Your config file | `words: [live]` |
| 2 | AWS tags | `Environment=production`, `Application=storefront`, `Component=api` |
| 3 | Words in the name | `storefront-prod-api` |
| 4 | The ECS cluster's name | `storefront-api` runs in cluster `shop-production` |
| 5 | The profile's name | `storefront-api` is read with profile `acme-staging` |

Rows 4 and 5 only give the **environment**, never the product. They are for names that say
nothing about where they run:

- **4, the cluster.** The service is `storefront-api`: no `prod` or `staging` in its name, and no
  tags. It runs in the ECS cluster `shop-production`, and that name says production, so the
  service is in production. Teams with one cluster per environment get this for free. App
  Runner services have no cluster, so this row never applies to them.
- **5, the profile.** Still nothing? Then the profile you picked decides. With one AWS account per
  environment, the profile is often named after it: everything read with `acme-staging` that
  says nothing else is in staging. A name like `acme-main` has no environment word, so this
  row says nothing for it. To set it anyway, list the profile under `environments:` in your config
  (see [the keys](#the-keys)).

When none of these says anything, two defaults follow:

| Order | Source | Example |
| --- | --- | --- |
| 6 | `unmarked:` in your config file | `unmarked: production` |
| 7 | A guess | `storefront` is production, because `storefront-staging` is staging |

The guess: when another service or database of the same product is in staging or dev, a name
that says nothing is guessed to be production. Many teams add `-staging` to staging's names and
leave production's plain. `:groups` marks each guess, and says how to make it sure. Guessing
production is the safe mistake: something shown red that need not be.

A service that still has no environment gets none. Home's top bar then adds a grey `?` badge, so
STAGING alone never shows for an account that also holds services it could not sort.

**Production always wins.** If any source says production, it is production, even when an
earlier source says something else. A service named `storefront-prod-api` with a wrong
`Environment=staging` tag shows as production, and `:groups` says why. Showing a production
service in red by mistake is much safer than the other way round.

### Environment words it knows

Names are split at `-`, `_`, `.`, `/`, `:`, and spaces. Case does not matter.

| Badge | Color | Words |
| --- | --- | --- |
| PRODUCTION | red | `prod`, `production`, `prd` |
| STAGING | amber | `staging`, `stage`, `stg`, `uat`, `preprod`, `pre-prod` |
| DEV | green | `dev`, `development`, `develop`, `sandbox`, `sbx`, `test`, `testing`, `qa` |
| your own name | blue | any environment you add in the config |
| the tag's value | grey | an `Environment` tag value Binnacle does not know, like `perf` |

A name with no environment word gets no badge from its name. Binnacle then uses the profile's
name, or shows none.

### Tags it reads

These follow AWS's tagging guide. Case does not matter.

| What | Tag keys |
| --- | --- |
| Environment | `Environment`, `Env`, `Stage` |
| Product | `Application`, `App`, `Project`, `Product` |
| Part | `Component`, `Role`, `Tier` |

### Products and parts

The product is what is left of the name once environment words and the part are taken out:
`storefront-prod-api` is product `storefront`, part `api`. Services of one product usually
share a first word, like `storefront-api` and `storefront-web`.

Parts it knows: `api`, `web`, `worker`, `frontend`, `backend`, `server`, `site`, `ui`, `app`,
`admin`, `jobs`, `cron`, `scheduler`, `queue`, `consumer`, `gateway`, `auth`, `proxy`, `db`.

## The keys

Every key may be left out.

```yaml
environments:        # your environments, in the order to show them
  - name: live       # the badge text
    production: true # red, and counted as production
    words: [prod]    # more words in names that mean it
    profiles: [acme-live]  # profiles that are wholly this environment

products:            # products whose names do not match their services' names
  - name: shop
    words: [storefront, store]

parts:               # your own words for parts
  - name: web
    words: [spa, frontend]

tags:                # more tag keys to read, before the usual ones
  environment: [deploy-env]
  product: [service-group]
  part: [layer]

unmarked: production # for names, tags, and profiles that say no environment
guess: false         # don't guess that plain names are production (on when left out)
buckets: false       # don't list S3 buckets, a call S3 bills (on when left out)
```

`unmarked` takes an environment listed under `environments`, or a usual word like `production`,
`staging`, or `dev`.

`guess` is on when left out. When a product has a name with `staging` (or `dev`) in it, and
another plain name like `ledger-web`, Binnacle guesses the plain one is production: many teams
name it that way, and guessing production is the safe mistake. If your plain names are dev or
sandbox copies, set `guess: false`. Those then show under NO ENV, unless a tag, a word in
the name, the profile, or `unmarked` places them. `unmarked` comes before the guess, so with
`unmarked` set the guess never runs anyway.

`buckets` is on when left out. To find each product's files, Binnacle lists the S3 buckets in the
profile's region once (and again on `r`). S3 bills that like any list request, about $0.000005 a
call. With `buckets: false` it never lists them: a product's buckets then come only from its
CloudFormation stacks, which is free, and buckets made by hand don't show.

An environment's `name` also counts as one of its words. An environment you add that is not
`production: true` keeps its usual color when its name is a known word (`staging` stays amber),
and is blue otherwise.

## Scenarios

### 1. Names already follow the pattern

```
storefront-staging-api   storefront-prod-api
helpdesk-api-staging     helpdesk-api-production
```

No config file needed. Word order does not matter.

### 2. One account for each environment

Profiles `acme-dev`, `acme-staging`, `acme-prod`, and service names without environment words
(`storefront-api`).

No config file needed: the profile's name gives the environment. If your profile names do not
say it (`acme-main`, `acme-live`), list them:

```yaml
environments:
  - name: staging
    profiles: [acme-main]
  - name: production
    production: true
    profiles: [acme-live]
```

### 3. Staging has a suffix, production has none

```
storefront-staging   storefront
helpdesk-staging     helpdesk
mailer
```

With no config file, `storefront` and `helpdesk` are guessed to be production, since their
staging twins exist. `mailer` has no twin, so it gets no environment, and Home shows a `?`
badge. To make every plain name production:

```yaml
unmarked: production
```

### 4. Environments are in tags, not names

Your names say nothing about where things run, like `ledger-worker` in every account. Tag each
service instead, as AWS's tagging guide suggests:

```
Environment = production
Application = ledger
Component   = worker
```

No config file needed. Binnacle reads the tags AWS returns with each service and database:

- `Environment` gives the environment. Its value is read like a word in a name: `production`,
  `prod`, and `prd` are production; `staging`, `stage`, and `stg` are staging, and so on. A
  value it does not know, like `perf`, becomes an environment of its own, with a grey `PERF`
  badge.
- `Application` gives the product, and `Component` the part (`api`, `worker`). Without them, both
  come from the name as usual.
- A tag wins over the name. The one exception: if the name says production, it is production
  whatever the tag says (see [Production always wins](#how-binnacle-sorts-with-no-config)).

If your team uses its own tag keys, name them, and Binnacle reads them before the usual ones:

```yaml
tags:
  environment: [deploy-env]
  product: [service-group]
```

With this, a service tagged `deploy-env = staging` and `service-group = ledger` is ledger in
staging. The usual keys (`Environment`, `Env`, `Stage`, and so on) still work too.

### 5. Your own word for production

**The problem.** Binnacle knows the usual environment words: `prod`, `production`, `staging`,
`dev`, and a few more (see [the list](#environment-words-it-knows)). Say your team calls
production `live`, so services are named like `storefront-live-api`. Binnacle does not know
`live`: it takes it as part of the product's name (`storefront-live`) and cannot tell the service
is in production. So there is no red badge, which is the dangerous mistake.

**The fix:**

```yaml
environments:
  - name: staging          # ① only for the order
  - name: live             # ② "live" is an environment
    production: true       # ③ and it is production
```

- **②** `live` is now an environment word, in names and in tag values. `storefront-live-api`
  reads as product **storefront**, part **api**, environment **live**.
- **③** `live` counts as production: a red `LIVE` badge, red rows on Who changed what, and the
  production checks on Risks (like a production database in only one zone). Without this line,
  `live` is an ordinary environment with a blue badge, and is not treated as production.
- **①** Binnacle knows `staging` already. It is listed only so the STAGING badge and grid column
  come **before** LIVE: this list sets the order, left to right.

**The other way.** If you don't want a new environment called LIVE, make `live` another word for
production:

```yaml
environments:
  - name: production
    words: [live]          # "live" means production too
```

Now `storefront-live-api` shows under the usual red **PRODUCTION** badge.

**Which to pick:**

- the first, if your team wants to see **LIVE** on screen;
- the second, if you only want `live` treated as production, and shown as **PRODUCTION**.

### 6. A product with several names

The web app is `shop-web`, but the API is `storefront-api`:

```yaml
products:
  - name: storefront
    words: [shop]
```

A product name with more than one word works too: `words: [customer-portal]` matches
`customer-portal-staging-api`.

### 7. Shared secrets between environments

Binnacle reads which secrets each service uses from AWS, so this needs no config. The Service
screen lists a service's secrets, `:secrets` shows which services share one, and `d` (Settings
diff) compares a staging service with its production twin, key by key.

## Check it

```
binnacle --config ./.binnacle.yaml
```

Then type `:groups`. The top of the screen says which config file is used. The **ENV FROM**
column says where each environment came from: `config`, `tag Environment`, `name`, `profile`,
`cluster`, `config unmarked`, or `guess`.
