# Wiring check

Check that secrets hold what services ask for: that every key is there, and that two environments
hold the same value, or a different one, where they should. It reads secret values, keeps only
fingerprints, and asks first.

## Get here and back

The Wiring check is `v`, in three places. Each lists the secrets it will read and waits for `y`
(read) or `n` (cancel); `esc` also cancels.

| Where | What `v` checks |
| --- | --- |
| [Service screen](service.md) | one service: is every key it asks for in its secrets? |
| [Settings diff](settings-diff.md) | two services: do their secrets hold the same values, and are keys missing? |
| [Every environment](every-environment.md) | one app everywhere: which environments share a value, and where is a key missing? |

The answer stays on that screen until you leave it. `v` again asks again.

## What it looks like

Before reading, on the Settings diff:

```text
  Read 2 secrets (2 in acme-main) to check 6 settings?
    acme-main  secretsmanager get-secret-value  storefront/staging
    acme-main  secretsmanager get-secret-value  storefront/prod
  AWS bills each Secrets Manager read: about $0.05 per 10,000; this is 2.
  Values are never shown or saved. Only fingerprints are kept.

  y read · n cancel · q quit
```

After `y` on the Service screen of `ledger-api` in `acme-staging`, whose secret lacks a key:

```text
 Secret keys
   ✘ NEW_FEATURE_KEY  key not in ledger/staging → no new task will
                      start
     3 of 4 keys found (read 1 secret; values are never shown)
```

When every key is there:

```text
 Secret keys
   ✔ all 3 keys found (read 2 secrets; values are never shown)
```

## Keys

The Wiring check has no screen of its own. It uses:

- `v` to start it, on the Service screen, the Settings diff, or the every-environment view;
- `y` to read the secrets listed, `n` or `esc` to cancel;
- `q` to quit, while it asks.

## What you see

### The question

- **The first line** counts the secrets it will read, by profile, and how many settings they
  feed. Each secret is read once, however many settings use it.
- **One line per secret** (up to four, then `…and N more`): the profile it is read with, the AWS
  CLI call that does the same (`secretsmanager get-secret-value` or `ssm get-parameter`), and the
  secret's name.
- **The cost line** shows when any secret is in Secrets Manager: AWS bills about $0.05 per 10,000
  reads. Parameter Store reads are free.
- Nothing is read until you press `y`.

### The answer

On the **Service screen**, the Secret keys section lists each key that is a problem, then a sum:

| Shown | Means |
| --- | --- |
| `✘ NAME  key not in ledger/staging → no new task will start` | the service asks for a key its secret does not have. ECS cannot start a new task; for App Runner, the next deploy will fail. |
| `? NAME  cannot read ...` | the secret could not be read, with AWS's reason |
| `✔ all 3 keys found` | every key is there. The `✔` shows only when all are found. |
| `3 of 4 keys found` | the rest are fine; the lines above say what is wrong |

On the **Settings diff**, secret rows change from `≠ other secret` to `= same value` or
`≠ value differs`, a missing key shows as `✘ key missing`, and a line under the header sums it up:
`Read 2 secrets: 1 same value · 2 different`. Values on the two sides that match under different
names show `↔ other name`. See the [glossary](../reference/glossary.md#settings-diff-results).

On **every environment**, `secret` cells become letters like any other value, `✘ key` marks a
missing key, and `? error` one that could not be read.

### Fingerprints

A fingerprint is a short code made from a value, like `fp 70eb`. Two equal fingerprints mean two
equal values. Binnacle makes them with a random key it picks each time it starts, so:

- a fingerprint cannot be turned back into the value, or checked against a guess outside
  Binnacle;
- fingerprints from two runs of Binnacle never match, so they are useless once you quit.

For a secret that holds JSON (most do), each key inside gets its own fingerprint, so a setting
that reads one key compares that key's value only.

## What is read, and what is kept

1. Binnacle lists the secrets the settings on screen come from. A setting that is not from a
   secret is not read.
2. After `y`, it reads each one: `secretsmanager:GetSecretValue`, or `ssm:GetParameter` with
   decryption, with the profile that owns the setting.
3. It turns each value into fingerprints, and the key names inside it, at once, and drops the
   value. The value is never shown, logged, written to disk, or copied.

What stays in memory until you leave the screen: key names and fingerprints.

## AWS calls

| Call | When | Cost | Asks first |
| --- | --- | --- | --- |
| `secretsmanager:GetSecretValue` | one per Secrets Manager secret listed | about $0.05 per 10,000 | yes |
| `ssm:GetParameter` (with decryption) | one per Parameter Store parameter listed | free (standard throughput) | yes |
| `kms:Decrypt` | made by AWS for you, only for a secret under your own KMS key | $0.03 per 10,000 after 20,000 free a month | part of the same yes |

These need permissions beyond the read-only policy: see the Wiring check statement on
[Permissions and costs](../permissions.md).

## Good to know

!!! note "It reads each secret with the profile of the service that uses it"

    On the Settings diff and every environment, secrets in other profiles are read with those
    profiles. If one of them is not allowed to read its secret, that one shows `cannot read` and
    the rest still work.

!!! tip "No secret, nothing to read"

    If no setting on screen comes from a secret, `v` says so and reads nothing.

## Questions

### Does Binnacle ever show a secret's value?

No. Not on screen, in a log, in a copied command, or in a file. It shows names, keys, and
fingerprints.

### Why does it ask every time?

Reading secrets is the one thing Binnacle does that touches values, and Secrets Manager bills each
read. So every `v` lists what it will read and waits for your yes.

### What does "no new task will start" mean?

ECS fetches a task's secrets when the task starts. If a key is missing, the task fails to start,
so a deploy or a restart of this service will fail until the key is added.

### Can I compare a secret with a plain setting?

Yes. Values that look secret, and secrets read with `v`, use the same fingerprints. On the
Settings diff, a secret on one side and plain text on the other shows `! secret / plain`, with
whether the values match.
