# Settings diff

Compare the settings of two services side by side, like staging with production, without seeing
a secret's value.

## Get here and back

- `d` on the [Service screen](service.md) opens the **pick screen**: choose the service to compare
  with. `enter` picks it and opens the **Settings diff**.
- `p` on the Settings diff opens the pick screen again, to compare with another service.
- `esc` on the Settings diff goes back to the Service screen. `esc` on the pick screen clears the
  filter first, then goes back to where you opened it: the Settings diff you pressed `p` on, as
  it was, or the Service screen.

The service you opened is always on the **left**. The one you pick is on the **right**.

## What it looks like

The pick screen, after `d` on `storefront-staging-api` in `acme-main`, a profile that holds
staging and production:

```text
  Compare storefront-staging-api (acme-main) with…
  profile acme-main   tab next profile

    helpdesk-api-production  ECS acme-main
    helpdesk-api-staging     ECS acme-main
    ledger-worker            ECS acme-main
  › storefront-prod-api      ECS acme-main
    storefront-staging-api   ECS acme-main · this one
    ledger-web               App Runner
    ledger-web-staging       App Runner
    reports                  App Runner
    storefront-prod-web      App Runner
    storefront-staging-web   App Runner

  ↑↓ move · tab profile · / filter · enter pick · esc back · ? help · q quit
```

`enter` on `storefront-prod-api` opens the Settings diff:

```text
  13 settings · 4 same · 7 different · 2 on one side · hide same: on
  left  storefront-staging-api (acme-main)   right  storefront-prod-api (acme-main)

    NAME                  STOREFRONT-STAGING-API      STOREFRONT-PROD-API         RESULT
  › MAPS_API_KEY          secret storefront/prod      secret storefront/prod      ! same secret
    WEBHOOK_SECRET        hidden · fp 275f            hidden · fp 275f            ! same value
    APP_ENV               staging                     prod                        ≠ different
    CDN_URL               –                           https://cdn.storefront.ex…  ▶ right only
    DATABASE_URL          postgres://app:•••@storef…  postgres://app:•••@storef…  ≠ different
    DB_PASSWORD           secret storefront/staging   secret storefront/prod      ≠ other secret
    DEBUG_TOOLBAR         on                          –                           ◀ left only
    FEATURE_NEW_CHECKOUT  true                        false                       ≠ different
    LEDGER_API_URL        https://ledger.staging.ex…  https://ledger.prod.examp…  ≠ different
    LEDGER_SHARED_SECRET  secret storefront/staging   secret storefront/prod      ≠ other secret
    SENTRY_DSN            hidden · fp 1da0            hidden · fp c3d2            ≠ different

  MAPS_API_KEY
    left   Secrets Manager storefront/prod-Pr5e6F → MAPS_API_KEY · account 456789012345
    right  Secrets Manager storefront/prod-Pr5e6F → MAPS_API_KEY · account 456789012345
    !      same secret in both.

  v values · m link · h hide same · p pick · c copy · esc back · ? help
```

Staging reads production's `MAPS_API_KEY`, and both have the same `WEBHOOK_SECRET`. Those two rows
come first, marked `!`.

## Keys

The pick screen:

<!-- keys: Settings diff: pick a service -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move |
| `tab` | show the services of the next profile |
| `/` | filter: show only services with this text |
| `enter` | compare with this service |
| `esc` | clear the filter, or go back |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

The Settings diff:

<!-- keys: Settings diff -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move between settings |
| `g` `G` | first, last setting |
| `v` | check values: read the secrets and compare them (asks first) |
| `m` | link this setting with one of another name; m again unlinks |
| `h` | hide or show settings that are the same |
| `p` | pick another service to compare with |
| `c` | copy the commands that read both services |
| `r` | read the right side again from AWS |
| `esc` | back to the Service screen |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

### The pick screen

It lists the services of one profile. Which profile it starts on:

- **This profile**, when it holds the same product in another environment. Here `acme-main`
  holds `storefront-staging-api` and `storefront-prod-api`, so it starts on `acme-main`, with the
  cursor on the production twin.
- **Otherwise the next profile** in the picker's list, with the cursor on a service of the same
  name, if there is one.
- After `p`, the profile you last compared with, on the service you last picked.

`tab` shows the next profile's services. `· this one` marks the service you opened. `/` filters
by name, cluster, or kind.

### The header

- **The first line** counts the settings: how many are the same, different, or on one side only,
  and whether `hide same` is on.
- **The second line** says which service is left and which is right, with their profiles.
- **Column titles** are the two profiles. When both services are in one profile, they are the two
  service names instead.
- After `v`, a third line sums up what reading the secrets found, like
  `Read 2 secrets: 1 same value · 2 different`. A missing key or a link that differs shows in red.

### The table

One row per setting name: an environment variable, or a secret ECS or App Runner passes in. When
a service has settings in more than one container, the name starts with the container's, like
`app › PORT`.

| In a value column | Means |
| --- | --- |
| a plain value | the setting's text, as AWS has it |
| `secret storefront/prod` | the value comes from this secret or parameter. It is not read until `v`. |
| `hidden · fp 275f` | plain text that looks secret, by its name or text. Only a fingerprint shows. |
| `postgres://app:•••@…` | an address with its password replaced by `•••` |
| `–` | this side does not have the setting |
| `= DB_PASS` | this side lacks the setting, but has its value under another name. Only for secrets read with `v` and values that look secret: plain values like `true` would match everywhere. |
| `""` | set, but empty |

The **RESULT** column compares the two sides. The words are in the
[glossary](../reference/glossary.md#settings-diff-results). Read them in three groups:

- **`=` and `↔`, in green:** the same. `↔ other name` means the value is on the other side under
  another name.
- **`≠`, `◀`, `▶`:** different, or on one side only. This is normal between environments: staging
  and production should have different database addresses.
- **`!` in amber, `✘` in red:** look at these. `! same secret` means both read the very same
  secret, as when staging reads production's key. `✘ key missing` means a service asks for a key
  its secret does not have.

Rows that need a look come first. With `hide same` on (the default), rows that are plainly the
same are hidden; `h` shows them. A row marked `!` stays, even when its values are the same.

### Under the table

The picked row in full: where each side's value comes from, with the secret's full name, the key
inside it, and its account. After `v`, each secret also shows its fingerprint, or why it could not
be read. A note under it explains the result, like `same secret in both`.

If either service reads settings from an env file in S3, a line says so: those are not read or
compared.

### Linking two names (`m`)

A shared secret often has a different name on each side. `m` on a row lists the settings on the
other side, most alike first. `enter` links the two, and they show as one row,
`LEDGER_SHARED_SECRET ↔ STOREFRONT_SHARED_SECRET`. A linked pair should hold the same value, so if
`v` finds they differ, the result is `✘ should match`. `m` on a linked row unlinks it. A link lasts
until you leave the Settings diff.

## AWS calls

| Call | When | Cost | Asks first |
| --- | --- | --- | --- |
| The Home calls (`ecs:ListServices`, `apprunner:ListServices`, and so on) | the pick screen, for the profile shown | free | no |
| `ecs:DescribeServices`, `ecs:DescribeTaskDefinition`, or `apprunner:DescribeService` | on `enter`, for the right side; `r` reads it again | free | no |
| `secretsmanager:GetSecretValue`, `ssm:GetParameter` | `v`, the [Wiring check](wiring-check.md) | Secrets Manager: about $0.05 per 10,000 | yes |

The left side is what the Service screen already read. Answers are kept for 10 seconds, so going
back and forth does not ask AWS again. See [Permissions and costs](../permissions.md).

## Good to know

!!! tip "Before `v`, `other secret` does not mean different"

    `≠ other secret` only says the two sides read different secrets. Their values may still be the
    same. Press `v` to read them: the result becomes `= same value` or `≠ value differs`.

## Questions

### Can I compare two services in the same profile?

Yes. The pick screen starts on your profile when it holds the same product in another
environment. Otherwise press `tab` until you are back on your profile.

### Why does a value say `hidden · fp` when it is not in a secret?

Its name or text looks secret, like an API key or a private key, so Binnacle shows a fingerprint
instead of the text. Two equal fingerprints mean the same value.

### Why is `! same secret` a warning?

Two environments reading one secret usually means one of them is wired wrong, like staging
reading production's key. If it is on purpose, the warning does no harm.

### Does `c` copy secret values?

No. It copies the AWS CLI commands that describe both services, so you can read the same data
yourself.

### Is a link (`m`) saved?

No. Links last until you leave the Settings diff. `r` keeps them.
