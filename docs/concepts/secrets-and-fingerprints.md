# Secrets and fingerprints

What Binnacle shows in place of a secret, when it reads one, and why a fingerprint is safe.

Binnacle never shows a secret's value: not on screen, in logs, in what it copies, or on disk. It
still lets you check that two settings hold the same value. Fingerprints make that possible.

## Three kinds of setting

A service's settings come in three kinds, and each is shown its own way:

| Kind | Example in the task definition | What Binnacle shows |
| --- | --- | --- |
| Plain | `LOG_LEVEL=info` | the value: `info` |
| Plain, but looks secret | `STRIPE_KEY=sk_live_...` | `hidden · fp 275f` |
| Secret | `DB_PASSWORD` from Secrets Manager | `secret ledger/staging`, and the key inside it |

Plain settings are plain text in the task definition, so anyone who can read the service can read
them. Binnacle shows them, with two exceptions.

## Plain settings that look secret

Some teams put secrets in plain settings. Binnacle hides a plain value when:

- **its name** sounds secret: it contains `secret`, `passw`, `pwd`, `token`, `credential`,
  `private`, `signing`, `salt`, `dsn`, `cert`, or ends in `key` (like `API_KEY` or `apiKey`);
- **its value** looks secret, whatever its name: an AWS access key, a private key
  (`-----BEGIN`), a Stripe or GitHub or Slack token, or a JWT.

It errs on the safe side, so `CACHE_KEY_PREFIX` is hidden too. A hidden setting shows only its
fingerprint.

A URL with a password in it, like `postgres://app:hunter2@db:5432/app`, shows with the password
replaced: `postgres://app:•••@db:5432/app`.

## Secrets

A setting that comes from Secrets Manager or Parameter Store shows the secret's **name**, the key
inside it if the setting reads one key, and its account. That is all the task definition holds:
a reference, like a locker number. The value stays in the locker.

`:secrets` lists the secrets in a profile, by name, with when each changed and which services read
it. It never reads a value. (Listing them is billed, so it asks first; see
[Permissions and costs](../permissions.md).)

## What a fingerprint is

A fingerprint is a short code made from a value, like `fp 275f`.

- **Equal values give equal fingerprints**, so two settings with the same fingerprint hold the
  same value, and two different fingerprints mean different values.
- **It cannot be turned back** into the value.
- **It cannot be checked against a guess** outside this run of Binnacle. The code is made with
  a random key that Binnacle makes when it starts and never saves (an HMAC-SHA256). Without that
  key, nobody can test "is it `hunter2`?" against a fingerprint they copied.
- **It means nothing after you quit.** The next run makes a new key, so the same value gets a
  different fingerprint. Fingerprints from two runs, or two machines, never match.

Binnacle shows only the first 4 characters. That is enough to compare two rows on one screen, and
too little to be worth anything elsewhere.

## When a secret's value is read

Only the [Wiring check](../screens/wiring-check.md) reads secret values, and only like this:

1. You press `v` on the Settings diff, the Service screen, or the every-environment view.
2. Binnacle lists the secrets it would read, says what the reads cost, and waits.
3. You press `y`. Anything else reads nothing.
4. Each value is read (`secretsmanager:GetSecretValue` or `ssm:GetParameter`), turned into
   fingerprints and key names at once, and dropped.

For a secret that holds JSON, which most do, each key inside gets its own fingerprint. So a setting
that reads key `password` is compared on that key's value, not the whole secret.

What stays in memory: key names and fingerprints. Nothing is written to disk, and nothing is shown
that would let anyone rebuild a value.

## Why compare values at all

Two common mistakes are invisible without values:

- **Staging reads production's secret.** Both show `secret storefront/prod`. The Settings diff
  marks it `! same secret` without reading anything.
- **Two services should share a value but do not.** `LEDGER_SHARED_SECRET` and
  `STOREFRONT_SHARED_SECRET` should match, but one was rotated. Only the fingerprints show it.

The first needs no read at all: the names give it away. The second needs `v`.

## Plain and secret together

Hidden plain settings and secrets read with `v` use the same per-run key. So a value kept in a
plain setting on one side and in a secret on the other can still be compared: equal fingerprints
mean the same value.

## What Binnacle never does with secrets

- Show, log, copy, or save a value. `c` on the Settings diff copies AWS CLI commands, not values.
- Read a value without asking you first, every time.
- Keep a fingerprint after you quit.

## See also

- [Wiring check](../screens/wiring-check.md): reading secrets with `v`, step by step.
- [Settings diff](../screens/settings-diff.md): comparing settings between two services.
- [Glossary: settings and secrets](../reference/glossary.md#settings-and-secrets).
- [Permissions and costs](../permissions.md): the billed calls and what they cost.
