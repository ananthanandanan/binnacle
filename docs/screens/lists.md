# Stacks, databases, and secrets

Three lists of what the profile holds besides its services: CloudFormation stacks, RDS databases,
and secret names, each with which services use it.

## Get here and back

- `:` then `stacks`, `databases`, or `secrets`, from any screen but the picker.
- On the Service screen, `[` `]` to a database, stack, or secrets row in the product column, then
  `enter`: the list opens with that row picked. For secrets, it shows only the ones that product
  reads in that environment, and the title says so, like `read by storefront in staging`.
- On Risks, `enter` on a database or stack risk opens its list on that row.
- `esc` clears the filter first, then goes back to where you opened the list: Home, the Service
  screen, or Risks. If you open a service from a list, and then another list from that service,
  `esc` steps back through each one, and the first list is as you left it.

## What it looks like

`:stacks`:

```text
  stacks · 6
    NAME                 STATUS                    CHANGED
  › ledger-dev           update rollback complete  40m ago
    helpdesk-dev         update complete           26h ago
    ledger-dev-base      create complete           90d ago
    ledger-dev-database  create complete           90d ago
    network-dev          create complete           200d ago
    storefront-dev       update complete           2h ago
  Stack ledger-dev · update rollback complete
  Why: The following resource(s) failed to update: [LedgerApiService].
  Made 90d ago · last changed 40m ago
  $ aws cloudformation describe-stacks --profile acme-dev
  / filter · c copy commands · r refresh · esc back · ? help · q quit
```

`:databases`:

```text
  databases · 3
    NAME               STATUS     NOTES                 USED BY                         ENGINE
  › helpdesk-db-dev    available  –                     helpdesk-api                    mysql 8.0…
    ledger-db-dev      available  –                     ledger-api                      aurora-po…
    storefront-db-dev  available  open to the internet  storefront-api, storefront-web  postgres …
  Database helpdesk-db-dev · instance
  db.t4g.medium · 50 GB · Multi-AZ no · encrypted yes · open to the internet no
  Address helpdesk-db-dev.cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com:3306
  Used by helpdesk-api (same stack helpdesk-dev)
  $ aws rds describe-db-clusters --profile acme-dev
  enter open service · / filter · c copy commands · r refresh · esc back · ? help · q quit
```

`:secrets`, which asks first:

```text
  secret names
  List the secret names? This reads names only, never values, with secretsmanager:ListSecrets,
  which AWS bills at about $0.05 per 10,000 calls (one call for every 100 secrets). Parameter
  Store names are free. Binnacle asks once for each profile and region, until you quit.
  y list them · n back · q quit
```

and after `y`:

```text
  secret names · 5
    NAME                         STORE               CHANGED   USED BY
  › helpdesk/dev                 Secrets Manager     40d ago   helpdesk-api
    ledger/dev                   Secrets Manager     70d ago   ledger-api
    storefront/dev               Secrets Manager     10d ago   storefront-api, storefront-web
    /acme/dev/feature-flags      Parameter (plain)   4d ago    none here
    /acme/dev/old-partner-token  Parameter (secure)  400d ago  none here
  helpdesk/dev · Secrets Manager · name only
  Changed 40d ago · last read 20h ago · rotates no
  Used by helpdesk-api
  $ aws secretsmanager list-secrets --profile acme-dev
  enter open service · / filter · c copy commands · r refresh · esc back · ? help · q quit
```

## Keys

<!-- keys: Stacks, databases, and secrets -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move |
| `g` `G` | first, last row |
| `/` | filter: show only rows with this text |
| `enter` | open the service that uses it (databases, secrets) |
| `c` | copy the AWS CLI commands that read this list |
| `r` | read the list again from AWS |
| `esc` | clear the filter, or go back to where you opened the list |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

Each list has a title with its count, like `stacks · 6`, a table, and under it the picked row in
full, then the first AWS CLI command that reads the same list. `c` copies every command.

### Stacks

Worst first, then by name.

| Column | Means |
| --- | --- |
| `NAME` | the stack's name |
| `STATUS` | CloudFormation's status in words: green when done; amber while it works, or after an update rolled back; red when it failed, including `rollback complete`, a stack whose creation failed |
| `CHANGED` | when it was last created or updated |

Below: `Why:` with CloudFormation's reason when it failed or rolled back, when it was made and last
changed, and `made by another stack` for a nested stack. `enter` does nothing on a stack.

### Databases

Sorted by name. Both instances and Aurora clusters.

| Column | Means |
| --- | --- |
| `NAME` | the instance or cluster ID |
| `STATUS` | RDS's status: green `available`, grey `stopped`, red when RDS says it failed, amber for anything else, like `backing-up` |
| `NOTES` | `open to the internet` (red) or `not encrypted` (amber); `–` when neither |
| `USED BY` | the services on Home that use it; `–` when none found |
| `ENGINE` | the engine and its version |

Below: its size, Multi-AZ, encryption, whether it is open to the internet, its address, and each
service that uses it with **how that is known**:

| Shown | Means |
| --- | --- |
| `settings` | the service's plain settings hold the database's address |
| `its secret` | the service reads the database's own RDS-managed secret |
| `same stack ...` | one CloudFormation stack made both |
| `stack export ...` | the service's stack imports an export that names the database |
| `secret ..., made by stack ..., which imports ...` | the service reads a secret made by a stack that imports the database's export |

No secret value is read for any of these. When none of them finds a service, it says so. A
service that reads a database address from a secret, but is linked to no database, shows `db?` on
Home's grid and in the product column instead (see the [glossary](../reference/glossary.md#marks)).

### Secret names

Secrets Manager first, then Parameter Store, each by name. **Names only: no value is read.**

| Column | Means |
| --- | --- |
| `NAME` | the secret's or parameter's name |
| `STORE` | `Secrets Manager`, `Parameter (secure)` for a SecureString, or `Parameter (plain)` |
| `CHANGED` | when its value last changed |
| `USED BY` | the services on Home that name it in their settings; `none here` when none do |

Below: when it changed and was last read, whether it rotates (Secrets Manager only), and which
services use it. `none here` only means no ECS or App Runner service in this profile and region
names it; other tools may use it.

### Other lines

- `Could not read ...` in amber: part of the list could not be read, often a missing permission.
- `None in this profile and region.`: the list is empty.
- `No service here uses it, so there is nothing to open.`: `enter` on a row with no users.

## AWS calls

| List | Call | Cost | Asks first |
| --- | --- | --- | --- |
| `:stacks` | `cloudformation:DescribeStacks` | free | no |
| `:databases` | `rds:DescribeDBClusters`, `rds:DescribeDBInstances` | free | no |
| `:secrets` | `secretsmanager:ListSecrets` | about $0.05 per 10,000 calls, one call per 100 secrets | yes, once for each profile and region, until you quit |
| `:secrets` | `ssm:DescribeParameters` | free | asked together with the one above |

Each list is read when it opens and on `r`. The links between databases and services come from
the background reads Home already made. See [Permissions and costs](../permissions.md).

## Good to know

!!! note "`enter` opens the first service only"

    When several services use a database or secret, `enter` opens the first one listed in
    `USED BY`. To open another, use `:` and its name.

!!! tip "Used by means on Home"

    `USED BY` and `none here` look only at the services on Home: this profile and region. A
    secret that a service in another account reads, or that a Lambda function reads, shows as
    `none here`.

## Questions

### Why does `:secrets` ask before listing?

Secrets Manager bills `ListSecrets` calls, about $0.05 per 10,000. Binnacle asks before any
billed call. Once you say `y`, it does not ask again for that profile and region until you quit.

### Does `:secrets` read my secrets?

No. It reads names, dates, and whether a secret rotates. Only the Wiring check (`v`) reads values,
after its own question, and it keeps only fingerprints.

### Why does a database show no users?

None of the five ways found a link: the address is not in plain settings, no service reads its RDS
secret, and CloudFormation does not connect them. If a service reads the address from a secret
of its own, Home's grid shows `db?` for that service instead.

### Why is a stack amber after it finished?

`update rollback complete` means an update failed and CloudFormation put the old one back. The
stack works, but the change you wanted did not happen. `Why:` says what failed.

### Can I see stacks of another region?

Yes: `:` then `region eu-central-1` switches the region for this profile, and the lists follow.
