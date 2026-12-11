# Permissions

Binnacle only reads. It never creates, changes, or deletes anything in AWS. This page lists every
AWS call it makes, the IAM permissions those calls need, and which ones cost money.

A test (`permissions_test.go`) checks this page against the code: if Binnacle starts making a call
that is not listed here, the build fails.

!!! tip "You don't need to set anything up"

    Binnacle uses whatever your profile is already allowed to do. If your usual role can look
    around your AWS account, most of Binnacle works with no setup. When something is not allowed,
    only that screen says so, with AWS's error naming the missing permission; the rest keeps
    working.

    The policy below is for two cases: an admin who wants a role **only for Binnacle**, with
    exactly what it needs and nothing more, or someone whose role lacks a few permissions and
    wants to know what to ask for.

## The short version

- Binnacle uses the profiles in `~/.aws/config` (or `--profile`, or `AWS_PROFILE`). It can do only
  what that profile's role allows.
- A missing permission is not fatal. The screen that needs it says "Something went wrong" with
  AWS's error, or an amber "Could not read" line, and the rest keeps working. Some background
  reads (databases, stacks, logins, files, sites) show less when they are refused.
- A few calls cost money: the cost tab, reading and listing secrets, and listing S3 buckets. All
  but the bucket list ask first, with the price; `buckets: false` turns the bucket list off. See
  [Calls that cost money](#calls-that-cost-money).
- Two things need extra permissions that you may want to keep apart: reading secret values for
  the Wiring check (`v`), and reading costs (`$`). Both ask you first, every time.

## The policy

If you or your admin make a role for Binnacle, give it this policy. It allows only reading, and
covers everything except the Wiring check and cost. Those two are statements below; to allow
them, add them to the policy's `Statement` list. To fill a gap in an existing role, add only the
actions it is missing.

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "BinnacleRead",
      "Effect": "Allow",
      "Action": [
        "amplify:ListApps",
        "amplify:ListBranches",
        "apprunner:DescribeService",
        "apprunner:ListServices",
        "apprunner:ListTagsForResource",
        "cloudformation:DescribeStackResources",
        "cloudformation:DescribeStacks",
        "cloudformation:ListExports",
        "cloudformation:ListImports",
        "cloudformation:ListStackResources",
        "cloudtrail:LookupEvents",
        "cognito-idp:ListUserPools",
        "ecr:DescribeImageScanFindings",
        "ecs:DescribeServices",
        "ecs:DescribeTaskDefinition",
        "ecs:DescribeTasks",
        "ecs:ListClusters",
        "ecs:ListServices",
        "ecs:ListTasks",
        "elasticloadbalancing:DescribeTargetHealth",
        "logs:FilterLogEvents",
        "rds:DescribeDBClusters",
        "rds:DescribeDBInstances",
        "s3:ListAllMyBuckets",
        "secretsmanager:ListSecrets",
        "ssm:DescribeParameters"
      ],
      "Resource": "*"
    }
  ]
}
```

`sts:GetCallerIdentity` (which account a profile is) needs no permission: AWS always allows it.

### Add: the Wiring check (`v`)

`v` on the Settings diff, the Service screen, or the every-environment view reads the values of
the secrets it lists, after you say yes. It turns each value into a short fingerprint in memory and
drops the value at once; it never shows, saves, or sends a value.

```json
{
  "Sid": "BinnacleWiringCheck",
  "Effect": "Allow",
  "Action": [
    "secretsmanager:GetSecretValue",
    "ssm:GetParameter",
    "kms:Decrypt"
  ],
  "Resource": "*"
}
```

`kms:Decrypt` is needed only for secrets and parameters encrypted with your own KMS key. Secrets
under AWS's default keys (`aws/secretsmanager`, `aws/ssm`) need no KMS permission. To allow fewer
secrets, replace `"*"` with their ARNs, like
`arn:aws:secretsmanager:eu-west-1:123456789012:secret:storefront/staging/*`.

Leave this statement out and `v` says that AWS refused; everything else still works.

### Add: cost (`$`)

```json
{
  "Sid": "BinnacleCost",
  "Effect": "Allow",
  "Action": "ce:GetCostAndUsage",
  "Resource": "*"
}
```

Cost Explorer must also be turned on for the account (once, in the Billing console). In an AWS
Organization, member accounts may need the management account to allow it.

## Calls that cost money

Prices are AWS's list prices in us-east-1 when this page was written. Check AWS's pricing pages
for your region.

| Call | When | Price | Asks first? |
|---|---|---|---|
| `ce:GetCostAndUsage` | the Cost tab, after `$` and then `y` | $0.01 per call | Yes, every time |
| `secretsmanager:GetSecretValue` | `v` (Wiring check), one call per secret listed | $0.05 per 10,000 calls | Yes: it lists the secrets, says what they cost, and waits for `y` |
| `secretsmanager:ListSecrets` | `:secrets`, and the secrets row of a product; one call per 100 secrets | $0.05 per 10,000 calls | Yes, once for each profile and region, until you quit |
| `s3:ListBuckets` | the background read for logins, files, and sites, once per profile and region (again on `r`) | billed as an S3 LIST request: $0.005 per 1,000 | No: see below |
| `kms:Decrypt` | `v`, made by AWS for you, only for secrets under your own KMS key | $0.03 per 10,000 after 20,000 free a month | Part of the `v` yes |

For a typical session these are fractions of a cent.

The bucket list does not ask: it runs in the background to find each product's files, and one
call costs about $0.000005, so a question would cost you more time than the call costs money. To
turn it off, put `buckets: false` in `.binnacle.yaml` (see [config](config.md)). Buckets then come
only from a product's stacks, which is free.

`logs:FilterLogEvents` has no per-call price on AWS's CloudWatch pricing page. Every other call
here is free to make.

## Every call, by screen

Calls use the profile's region, except Cost Explorer, which is always `us-east-1`.

| Screen or key | Calls | When |
|---|---|---|
| Picking a profile | `sts:GetCallerIdentity` | once, for the account number in the top bar |
| Home | `ecs:ListClusters`, `ecs:ListServices`, `ecs:DescribeServices`, `ecs:DescribeTaskDefinition`, `apprunner:ListServices`, `apprunner:DescribeService`, `apprunner:ListTagsForResource` | on open and on `r` |
| Home and Service, in the background | `rds:DescribeDBClusters`, `rds:DescribeDBInstances`, `cloudformation:DescribeStacks`, `cloudformation:ListExports`, `cloudformation:ListImports`, `cloudformation:ListStackResources`, `cognito-idp:ListUserPools`, `s3:ListBuckets`, `amplify:ListApps`, `amplify:ListBranches` | once per profile and region, and on `r`. `ListImports` runs once per export that names a database; `ListStackResources` once per stack of a product on screen |
| Service screen | `ecs:DescribeServices`, `ecs:DescribeTaskDefinition`, `apprunner:DescribeService`, `cloudformation:DescribeStackResources`, `cloudformation:DescribeStacks` | on open and on `r` |
| Tasks (`t`) | `ecs:ListTasks`, `ecs:DescribeTasks` | on open and on `r` |
| Logs (`l`) | `logs:FilterLogEvents` | on open, then every 3 seconds while following (`f`) |
| Deploy watch (`w`) | `ecs:DescribeServices`, `ecs:DescribeTaskDefinition`, `ecs:ListTasks`, `ecs:DescribeTasks`, `elasticloadbalancing:DescribeTargetHealth` | every 5 seconds while open |
| Settings diff (`d`) | the Home calls for the profile you pick from, then the Service screen calls for the service you pick | on pick |
| Every environment (`e`), Logs in another environment (Logs `t`) | the Home service-list calls, for **every profile** in `~/.aws/config`; then the Service screen calls for each match | on `e` or `t` |
| Wiring check (`v`) | `secretsmanager:GetSecretValue`, `ssm:GetParameter` (with decryption) | after you say `y` to the list |
| `:stacks` | `cloudformation:DescribeStacks` | on open and on `r` |
| `:databases` | `rds:DescribeDBClusters`, `rds:DescribeDBInstances` | on open and on `r` |
| `:secrets` | `secretsmanager:ListSecrets`, `ssm:DescribeParameters` | after you say `y`, once per profile and region; then on open and on `r` (names only, never values) |
| Who changed what (`:changes`, `h`) | `cloudtrail:LookupEvents` | 50 events a page; more on scroll |
| `:risks` | `ecr:DescribeImageScanFindings`, `cloudformation:DescribeStacks`, `rds:DescribeDBClusters`, `rds:DescribeDBInstances` | on open and on `r` |
| Cost tab (`$`) | `ce:GetCostAndUsage` | after you say `y` |

`e` and Logs `t` reach every profile, so the profiles you want them to compare need these
permissions too.

## What Binnacle never does

- No call that creates, changes, or deletes anything.
- No secret value on screen, in logs, in exports, or on disk. The Wiring check keeps only short
  fingerprints, in memory.
- No data sent anywhere but AWS. Binnacle has no server and no telemetry.
