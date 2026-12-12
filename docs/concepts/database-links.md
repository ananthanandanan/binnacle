# Database links

How Binnacle knows which services use which database, without reading a single secret.

Most services reach their database through a secret: the address and password sit in Secrets
Manager, and the service reads them when it starts. Binnacle does not read secret values on its
own, so it cannot look inside to see which database a secret points at. It follows the trail AWS
leaves instead.

## The locker number, not what is inside

A secret's ARN is like a locker number:

```text
arn:aws:secretsmanager:eu-west-1:123456789012:secret:ledger/staging-St3c4D
```

Binnacle can see which locker each service opens: the service's settings say so. It cannot see
what is in the locker without opening it, and opening it (reading the value) is billed and
sensitive, so it never does that on its own. Only the [Wiring check](../screens/wiring-check.md)
opens lockers, after you say yes, and it keeps only fingerprints.

So a link is found by what is around the database and the service, never by what is in a secret.

## What "linked" means

A service and a database are **linked** when one of five things is true. Binnacle tries them in
this order, and the first one found is the one it shows:

| Kind | Shown as | How it is known |
| --- | --- | --- |
| 1 | `settings` | a plain setting holds the database's address |
| 2 | `its secret` | the service reads the secret RDS keeps for the database |
| 3 | `same stack` | one CloudFormation stack made both |
| 4 | `stack export` | one stack exports the database, and the stack that made the service imports it |
| 5 | `secret ..., made by stack ..., which imports ...` | a stack imports the database's export and makes a secret, and the service reads that secret |

`:databases` shows each database's users and the kind, and the product column shows linked
databases next to the service.

## 1. An address in plain settings

```yaml
# The service's task definition
environment:
  - name: DATABASE_HOST
    value: ledger-db-staging.cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com
```

The address is in plain text, so Binnacle matches it against each database's addresses.

## 2. The database's own RDS secret

With **Manage master credentials in AWS Secrets Manager** turned on, RDS keeps the database's
password in a secret of its own, named like `rds!db-1a2b3c4d`. RDS says which secret that is when
Binnacle reads the database. The service's task definition names the same secret:

```yaml
secrets:
  - name: DB_PASSWORD
    valueFrom: arn:aws:secretsmanager:eu-west-1:123456789012:secret:rds!db-1a2b3c4d-AbCdEf
```

Two locker numbers match, so the service uses that database. Nothing is opened.

If your team makes the secret itself, like `ledger/staging` with `DB_HOST` and `DB_PASSWORD` in it,
this kind finds nothing. AWS's description of the database (what the RDS console shows, not data
inside the database) does not name that secret. The only link is the address written inside the
secret, which Binnacle does not read. Binnacle then looks at the CloudFormation stacks that made
the database and the service (kinds 3 to 5 below). When no stack made them, the link cannot be
proven, and the service shows `db?`.

## 3. One stack made both

```yaml
# Stack ledger-staging
Resources:
  Database:   { Type: AWS::RDS::DBInstance, ... }
  ApiService: { Type: AWS::ECS::Service, ... }
```

The stack's list of what it made has both, so they belong together.

## 4. A stack export

```yaml
# Stack platform-staging: makes the database and shares its address
Outputs:
  DbHost:
    Value: !GetAtt Database.Endpoint.Address
    Export: { Name: platform-staging-db-host }

# Stack ledger-staging: makes the service and imports the address
Resources:
  ApiService:
    ...
        Environment:
          - Name: DB_HOST
            Value: !ImportValue platform-staging-db-host
```

The export's value is the database's address (or its name, or its RDS secret), and the stack that
made the service imports it.

## 5. A secret made by a stack that imports the database

A common layout splits the work over three stacks:

```yaml
# Stack platform-staging: the database, exported
Outputs:
  DbHost: { Value: ..., Export: { Name: platform-staging-db-host } }

# Stack ledger-staging-base: the product's access, and its secret
Resources:
  AppSecret:
    Type: AWS::SecretsManager::Secret
    Properties:
      SecretString: !Sub
        - '{"host":"${Host}", ...}'
        - Host: !ImportValue platform-staging-db-host

# Stack ledger-staging: the service, reading that secret
#   secrets: DATABASE_URL from ledger-staging-base's AppSecret
```

The base stack imports the database's export and makes a secret. The service reads that secret.
Binnacle shows it as `secret ledger/staging, made by stack ledger-staging-base, which imports
platform-staging-db-host`.

## What Binnacle reads for this

All free, read once per profile and region in the background, and again on `r`:

- the databases (`rds:DescribeDBInstances`, `rds:DescribeDBClusters`), with their addresses and
  RDS secrets;
- the exports (`cloudformation:ListExports`), and which stacks import each export that names a
  database (`cloudformation:ListImports`);
- what each stack made (`cloudformation:ListStackResources`): the stacks of the products on Home,
  and the stacks that import a database's export.

No secret value is read for any of this. See [Permissions and costs](../permissions.md).

## db?: an address nothing links

Sometimes a service reads a database address from a secret, by a setting named like
`DATABASE_URL`, `DB_HOST`, or `PGHOST`, but none of the five ways links it to a database. The grid
and the product column then show `db?`.

`db?` is **not an error**. The service may be fine. It means Binnacle could not prove which
database it uses. A database made by hand, or a secret filled in by hand, leaves no trail to
follow. Open the `db?` row in the product column: it names the setting and the secret, and lists
any database named like the product, which may be the one.

To turn a `db?` into a link, make the connection visible to AWS: put the secret or the database in
the same stack as the service, export the database from its stack and import it, or use the
database's own RDS secret.

## When a database shows no users

On `:databases`, `USED BY` is `–` when no service on Home is linked. The database may be used by
something Binnacle does not read, like a Lambda function, a service in another account, or one in
another region; or the service reads its address from a secret with no trail.

## See also

- [Stacks, databases, and secrets](../screens/lists.md): the `:databases` list and its link kinds.
- [Service](../screens/service.md): the product column and its `db?` row.
- [Secrets and fingerprints](secrets-and-fingerprints.md): what Binnacle shows instead of values.
- [What is this service wired to?](../guides/what-is-this-wired-to.md)
