# Binnacle

**A read-only terminal app for looking at an AWS account at a glance.**

A binnacle is the stand in front of a ship's wheel that holds the compass. This tool does the same
for AWS: pick a profile, see your services, and check their status, logs, and settings without
long AWS CLI commands or walls of JSON.

```
 binnacle DEMO (made-up data) · profile acme-main · account 456789012345 · region eu-west-1    STAGING   PRODUCTION   ?

  Products (4) · read at 15:38:39

    PRODUCT     ▸ STAGING                                     PRODUCTION                            NO ENV
  › helpdesk    ▸ ◐ api 0/1 ● db +3        049b154 deploying  ● api 2/2 ● db +3        7d8242f 14d  –
    ledger        ● web ● db               974fe00 5h         ● worker 1/1 ● web ● db  af5d7e6 3d   –
    reports       –                                           –                                     ○ app db?  ed0cc12 30d
    storefront    ● api 1/1 ● web ● db +2  298c84d 2h         ● api 2/2 ● web ● db +2  576f4c4 11d  –

  Needs attention
  ◐ helpdesk-api-staging: deploy running (3m)
  ○ reports: paused
  ▲ helpdesk-db-staging: not encrypted at rest
    2 more on :risks
```

*Home in the demo (`binnacle --demo`): each product in each environment, with its parts and
their state. Every name and number here is made up.*

## What it is

- **One screen per question.** What runs where, and is it healthy? Why did this deploy fail? What
  do the logs say? Is staging set up like production? Who changed this, and when? What should I
  fix, and what does the account cost?
- **Products and environments, not just resources.** Binnacle sorts each service and database into
  a product (Storefront), an environment (staging), and a part (api), from your tags and names.
  Production is always marked in red.
- **The command behind every answer.** Each screen shows the AWS CLI commands that read the same
  data, so you can check the answer and learn the commands.
- **One binary.** No AWS CLI, no runtime, nothing else to install. It uses your existing AWS
  profiles, SSO included.

## What it is not

- **It never changes anything.** Binnacle only reads. It never creates, changes, or deletes
  anything in AWS. [Permissions and costs](permissions.md) lists every call it makes and gives a
  ready read-only IAM policy.
- **It never shows a secret's value.** Only names and keys. One check, the Wiring check, reads
  secret values to compare them, and only after you say yes. It keeps a short fingerprint of each
  value in memory and drops the value at once.
- **It does not spend money behind your back.** The few calls AWS bills for ask first and say
  what they cost. The one exception, listing S3 buckets, costs about $0.000005 a call and can be
  turned off.
- **No telemetry.** It talks to AWS and nothing else, and writes nothing to disk.

## Try it

```bash
go install github.com/ananthanandanan/binnacle@latest
binnacle --demo
```

`--demo` shows made-up data and makes no AWS calls, so you can look around before pointing it at
an account. Other ways to install are on the [Install](start/install.md) page. Then:

- [First run](start/first-run.md): profiles, logins, and regions.
- [A 5-minute tour](start/tour.md): the main screens, in the demo.
