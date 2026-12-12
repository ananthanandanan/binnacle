# What is this service wired to?

Use this before changing a service, a database, or a secret: to see what else uses it, and
whether the secrets it reads really hold what it asks for.

The example is `storefront-api` in the demo profile `acme-dev`.

## 1. Open the service on a wide window

The product's column shows on the left when the window is 100 columns or wider. It lists
everything Binnacle found for the product, by environment: its services, its database, its files,
logins, and sites, its stacks, and the secrets it reads.

```text
  / storefront               │ storefront-db-dev  DEV
                             │ RDS database · instance
  DEV                        │
   ● api                 ecs │ Database
   ● web          app runner │   Engine     postgres 16.4
  ›  db                  rds │   Status     available
     acme-images          s3 │   ...
     login           cognito │
   ● storefront        stack │ Used by
     secrets               1 │   storefront-api · settings
                             │   storefront-web · settings
```

## 2. Move through the column with `[` and `]`

The right side follows the row you are on:

- **A service** opens in place. `esc` still goes back to where you started.
- **`db`** shows the database, and **how** each service is linked to it. `settings` means the
  service's plain settings hold its address. The other ways are its own RDS secret, the same
  CloudFormation stack, a stack export, or the stack that made a secret the service reads. No
  secret value is read for any of them.
- **A stack** shows its status, and why it failed if it did.
- **`secrets`** lists the secrets the product's services read, with the keys each one asks for.
  Names and keys only:

```text
                             │ Secrets read by storefront  DEV
                             │ Names and keys only, from the services' settings. No value is read.
                             │
                             │   storefront/dev-Dv1a2B · Secrets Manager
                             │     read by storefront-api, storefront-web · keys DB_PASSWORD, MAPS_API_KEY,
                             │     LEDGER_SHARED_SECRET
```

`enter` on a `db`, stack, or `secrets` row opens its list, on that row.

## 3. Check the secrets hold every key with `v`

A service can take settings from a secret: its task definition says which secret, and which key
in it.

```text
DB_PASSWORD  from secret ledger/staging, key DB_PASSWORD
API_TOKEN    from secret ledger/staging, key API_TOKEN
```

If someone forgot to add `API_TOKEN` to `ledger/staging`, the service still asks for it, and its
next task fails to start. The settings cannot show this: only the secret itself knows its keys, and
Binnacle does not open a secret unless you ask.

Press `v` on the Service screen to ask:

1. Binnacle lists the secrets it would read, and what AWS bills for that: about $0.05 per 10,000
   reads, so a fraction of a cent.
2. Press `y`. Binnacle reads each secret and checks that every key the service asks for is there.
   A key that is not shows as `✘ key missing`.
3. No value is shown or kept. Each value becomes a short fingerprint in memory, and the value is
   dropped at once. Equal values give equal fingerprints, so Binnacle can still say two values
   match. See [secrets and fingerprints](../concepts/secrets-and-fingerprints.md).

## If you see `db?`

`db?` means a service reads a database address from a secret, and Binnacle could not prove which
database it is. It is not an error. On the row:

```text
  Database not found  NO ENV
  These read a database's address from a secret:

    reports · DATABASE_URL from reports/prod, key DATABASE_URL
  ...
  Named like this product, but nothing links it:
    reports-db-old
  It may be the one. :databases shows it.
```

Binnacle never reads a secret's value on its own, so a database and a secret made by hand leave
nothing to follow. To link them, make them in one CloudFormation stack, or export the database
from its stack and import it where the secret is made.

## If you want the whole account

- `:databases` lists every database, with the services that use each one and how that is known.
- `:secrets` lists every secret name, and which services read it. Listing secrets is billed (about
  $0.05 per 10,000 calls), so it asks first, once per profile and region.
- `:stacks` lists every stack, worst first.

`enter` on a database or secret opens the first service that uses it.

## If a secret is shared

`⚑ 2 services` on [Who changed what](who-changed-what.md) marks a secret that more than one
service reads: a change to it reaches all of them. The secrets row and `:secrets` show which.

## See also

- [Service](../screens/service.md), [Stacks, databases, and secrets](../screens/lists.md),
  [The Wiring check](../screens/wiring-check.md)
- [Database links](../concepts/database-links.md),
  [Secrets and fingerprints](../concepts/secrets-and-fingerprints.md)
