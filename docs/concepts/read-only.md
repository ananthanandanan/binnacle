# Read only

What "Binnacle only reads" means, how it is kept true, and what Binnacle never does.

Binnacle is safe to open on production. It looks at your AWS account and changes nothing in it:
no deploy, restart, scale, delete, or tag. If you need to change something, it shows you where and
copies the AWS CLI command to read more, and you make the change with your own tools.

## Every call is a read

Every AWS permission Binnacle uses starts with a reading verb:

| Verb | Examples |
| --- | --- |
| `Describe` | `ecs:DescribeServices`, `rds:DescribeDBInstances` |
| `List` | `ecs:ListTasks`, `cloudformation:ListExports` |
| `Get` | `secretsmanager:GetSecretValue`, `ce:GetCostAndUsage` |
| `Filter`, `Lookup` | `logs:FilterLogEvents`, `cloudtrail:LookupEvents` |
| `Decrypt` | `kms:Decrypt`, made by AWS for you when the Wiring check reads a secret |

None of them can create, change, or delete anything. The full list, by screen, is on
[Permissions and costs](../permissions.md).

## How it is kept true

A test, `permissions_test.go`, reads Binnacle's code and finds every AWS call in it. The build
fails when:

- the code makes a call that [Permissions and costs](../permissions.md) does not list; or
- the page's policy lacks the permission that call needs.

So a new call cannot slip in unseen: it has to be added to the page, where anyone can read it.
Binnacle's own rules for contributors say no call that creates, changes, or deletes may be added.

## A policy that only reads

You do not need a special role: Binnacle uses whatever your profile can do, and a screen that is
refused says so while the rest keeps working.

If you want to be sure, give Binnacle a role with only the policy on
[Permissions and costs](../permissions.md). It allows reading and nothing else, so even a bug in
Binnacle could not change your account. The two parts that read the most sensitive things, secret
values and cost, are separate statements you can leave out.

## Reading is not always harmless

Two kinds of read need care, and Binnacle treats them so:

- **Reading a secret's value.** Only the [Wiring check](../screens/wiring-check.md) does it,
  after you say yes to the list. The values become fingerprints at once and are dropped. See
  [Secrets and fingerprints](secrets-and-fingerprints.md).
- **Reads that cost money.** A cost read, a secret read, or a secret list asks first. See
  [Costs](costs.md).

## What Binnacle never does

- **No change to AWS.** No call that creates, changes, or deletes anything.
- **No secret value shown.** Not on screen, in logs, in what it copies, or on disk.
- **No writes to disk.** Binnacle keeps everything in memory and forgets it when you quit. It
  reads your AWS config and `.binnacle.yaml`, and writes nothing.
- **No telemetry.** Binnacle talks to AWS and nothing else. There is no Binnacle server.
- **No logging in for you.** If a login is missing or old, Home tells you which command to run,
  like `aws sso login --profile acme-dev`, and `r` tries again after you run it.
- **No other programs run.** Binnacle does not start the AWS CLI or a browser. `c` puts commands
  on your clipboard. You choose whether to run them.

## What about the clipboard?

`c` copies the AWS CLI commands behind a screen, so you can read the same data yourself. It never
copies a secret value: the commands name a service or a secret, and running them is up to you.
A copied command needs the same permissions as the screen, and a billed one is billed when you run
it.

## Why read only

A tool that can only read can be opened on production without a second thought, by anyone on the
team, at 3 a.m. during an incident. A tool that can restart a service needs care, review, and
trust. Binnacle stays on the first side, on purpose.

## See also

- [Permissions and costs](../permissions.md): every call, the policy, and the billed calls.
- [Costs](costs.md): the calls that cost money.
- [Secrets and fingerprints](secrets-and-fingerprints.md): what is shown in place of a secret.
