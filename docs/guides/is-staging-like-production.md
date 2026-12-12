# Is staging set up like production?

Use this before a release, or when something works in staging and not in production: to find the
settings and secrets that differ, and the ones that should not.

The example is `storefront-staging-api` in the demo profile `acme-main`, which holds staging and
production in one account.

## 1. Compare two services with `d`

On the Service screen, press `d`. The pick screen opens on the same product in the other
environment, when this profile holds it. Otherwise on the next profile (`tab` goes through them):

```text
  Compare storefront-staging-api (acme-main) with…
  profile acme-main   tab next profile

  › storefront-prod-api      ECS acme-main
    storefront-staging-api   ECS acme-main · this one
```

Press `enter`. The **Settings diff** lines up both services' settings, the ones worth a look first:

```text
    NAME                  STOREFRONT-STAGING-API           STOREFRONT-PROD-API              RESULT
  › MAPS_API_KEY          secret storefront/prod           secret storefront/prod           ! same secret
    WEBHOOK_SECRET        hidden · fp bd5c                 hidden · fp bd5c                 ! same value
    APP_ENV               staging                          prod                             ≠ different
    CDN_URL               –                                https://cdn.storefront.example…  ▶ right only
    DB_PASSWORD           secret storefront/staging        secret storefront/prod           ≠ other secret
    DEBUG_TOOLBAR         on                               –                                ◀ left only
```

## 2. Read the results

- **`!` rows come first.** `! same secret`: staging reads production's own secret here. `! same
  value`: a value that looks secret is the same in both. Both are usually mistakes.
- **`▶ right only`, `◀ left only`**: a setting only one side has. A new setting added to staging
  and not yet to production shows like this.
- **`≠ different`** on a plain value is often right: each environment has its own address.
- **`≠ other secret`**: each side reads its own secret. Their values are not read yet.

Every result is in the [glossary](../reference/glossary.md#settings-diff-results). `h` shows the
settings that are the same too.

## 3. Compare secret values with `v`

`v` lists the secrets it will read, says what AWS bills for that (about $0.05 per 10,000 reads),
and waits for `y`. Each value becomes a fingerprint in memory and is dropped:

```text
  Read 2 secrets: 1 same value · 2 different

    DB_PASSWORD           secret storefront/staging        secret storefront/prod           ≠ value differs
```

`≠ other secret` becomes `= same value` or `≠ value differs`. A key a service asks for that its
secret does not have shows `✘ key missing`.

## 4. See every environment at once with `e`

Back on the Service screen, `e` finds the same app in **every profile**: the same product and
part, sorted the way Home sorts them. Equal values share a letter:

```text
  5 services · 14 settings · 3 need a look · hide same: on

    NAME                  acme-dev      acme-staging  acme-prod     staging       production
  › FEATURE_NEW_CHECKOUT  A             A             B             A             B
    LOG_LEVEL             A             B             B             B             B
    WEBHOOK_SECRET        A             B             B             B             B
    APP_ENV               A             B             C             B             C
```

`A B C` is normal: one value per environment. A row where one environment differs from values
others share **needs a look**, and comes first. Each environment counts once, even when it shows
in two columns, as staging does here. `v` works here too.

## If a setting has another name on the other side

This happens when you compare two services that talk to each other. Storefront and Ledger share a
password, and each names it after the other side:

```text
Storefront:  LEDGER_SHARED_SECRET
Ledger:      STOREFRONT_SHARED_SECRET
```

The diff lines settings up by name, so the two land on different rows, and each looks missing on
the other side.

- **Binnacle pairs them when the values are equal.** After `v` has read the secrets, the row says
  `↔ STOREFRONT_SHARED_SECRET on the right`: the same value under another name. It pairs only
  secrets and values that look secret. Plain values like `true` or `8080` would match all over.
- **Pair them by hand when they differ.** Press `m` on one row and pick the other. Now Binnacle
  knows the two should be equal. After `v`, a pair whose values differ shows `✘ should match`:
  someone changed the password on one side only, and calls between the two will fail. `m` on the
  pair again unlinks it.

## If the right service is not offered

The pick screen, after `d`, lists the services of one profile at a time. So when you compare
`storefront-staging-api` in `acme-staging` with production, the production service is in
`acme-prod`, and not in the first list.

- `tab` shows the next profile's services. Press it until you reach `acme-prod`.
- `/` filters the list by part of a name.

Picked the wrong one? `p` on the Settings diff opens the pick screen again. `esc` there goes back
to the diff you had.

## If `e` misses an environment

The service there was sorted into another product or part. `:groups` shows how each one was
sorted. A tag or the [config file](../config.md) fixes it. See
[Is it in the wrong environment?](wrong-environment.md).

## See also

- [Settings diff](../screens/settings-diff.md), [Every environment](../screens/every-environment.md),
  [The Wiring check](../screens/wiring-check.md)
- [Secrets and fingerprints](../concepts/secrets-and-fingerprints.md)
