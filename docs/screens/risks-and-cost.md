# Risks and cost

See what to fix in the account, worst first, with how to fix each; and, if you ask, what the
account costs this month.

## Get here and back

- `:` then `risks` opens the **Risks** tab. `:` then `cost` opens the **Cost** tab.
- `tab` or `shift+tab` switches between the two. `$` goes to Cost and asks to read it.
- `enter` on a risk opens what it is about: the service that uses it, or else the database or
  stack, picked in its list.
- `esc` goes back to where you opened it: Home, a service, a list, or another screen.

When Home shows the products grid, its Needs attention also lists the top risks, with
`N more on :risks`.

## What it looks like

`:risks` in `acme-dev`:

```text
  ▸ Risks · 3     Cost   tab switch

    LEVEL  KIND      WHAT                    RISK
  › HIGH   database  storefront-db-dev       open to the internet
    HIGH   image     storefront-api:b3168ad  2 critical, 11 high
    MED    image     ledger-api:e3c9aa1      4 high

  Fix: Turn off "Publicly accessible" on the database, so only apps inside its network can reach
  it. Check its security group too: it should not allow 0.0.0.0/0.
  Used by storefront-api, storefront-web · enter opens storefront-api
  No scan for 1 image, so its risks are unknown.
  $ aws rds describe-db-instances --profile acme-dev (c copies all)

  enter open · $ cost · c copy commands · r refresh · esc back · ? help · q quit
```

`$` asks before reading cost:

```text
    Risks · 3   ▸ Cost   tab switch

  Read cost? This makes one ce:GetCostAndUsage call, which AWS bills at $0.01. It reads this month
  so far and last month, by AWS service, for the whole account. The answer is kept until you quit.

  $ aws ce get-cost-and-usage --time-period Start=2026-11-01,End=2026-12-11 --granularity MONTHLY…

  y read cost ($0.01) · n cancel · q quit
```

After `y` (in `acme-main`):

```text
    Risks · 3   ▸ Cost   tab switch

  This month so far $264.55 (Dec 1–Dec 10) · last month $935.73

    AWS SERVICE                         THIS MONTH  LAST MONTH
    Amazon Relational Database Service     $120.40     $432.35
    Amazon Elastic Container Service        $73.05     $249.15
    AWS App Runner                          $42.45     $150.80
    Elastic Load Balancing                  $13.10      $50.22
    Amazon CloudWatch                        $8.70      $29.91
    Amazon Simple Storage Service            $3.05      $11.90
    AWS Secrets Manager                      $2.80       $8.40
    AWS Key Management Service               $1.00       $3.00

  Whole account, all regions · read 0s ago · kept until you quit · $ again: $0.01
```

## Keys

<!-- keys: Risks and cost -->

| Key | Does |
| --- | --- |
| `tab` `shift+tab` | switch between risks and cost |
| `↑` `↓` `k` `j` | move between risks, or scroll the cost |
| `enter` | open the service a risk is about, or its list; on Cost, read cost |
| `$` | read cost: one ce:GetCostAndUsage call, billed $0.01 (asks first) |
| `y` `n` | while it asks: read cost, or don't |
| `c` | copy the AWS CLI commands behind this tab |
| `r` | look for risks again |
| `esc` | back to where you opened it |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

### The Risks tab

| Column | Means |
| --- | --- |
| LEVEL | `HIGH` in red, `MED` in amber, `LOW` in grey. The list is worst first. |
| KIND | `database`, `stack`, `service`, or `image` |
| WHAT | the database, stack, service, or image (`name:tag`) |
| RISK | what is wrong, in a few words |

What Binnacle looks for:

| Risk | Level |
| --- | --- |
| a database open to the internet (publicly accessible) | HIGH |
| a database not encrypted at rest | HIGH in production, else MED |
| a production database in one zone (no Multi-AZ) | LOW |
| a stopped database | LOW. AWS starts it again after 7 days, and bills its storage meanwhile. |
| a stack that failed to create (`ROLLBACK_COMPLETE`) | LOW: nothing in it runs |
| a stack in a failed state, like a rollback that failed | MED: the next deploy through it will fail |
| a service reading a secret from another account | MED: like staging reading production's key |
| an image whose ECR scan found critical findings | HIGH |
| an image whose scan found high findings | MED |

Production is told by the database's name, tags, and profile, as everywhere in Binnacle (see the
[config file](../config.md)).

Under the list, for the picked risk:

- a detail line, when there is one, like why a stack failed;
- **Fix:** what to do about it, in AWS's terms;
- **Used by:** the services on Home that use it, and which one `enter` opens.

Then, for the whole tab:

- `Could not read ...` in amber for a read that failed, like the databases;
- `No scan for N images, so their risks are unknown.` for images ECR has not scanned;
- the first AWS CLI command behind the tab; `c` copies them all.

When nothing is found, the tab says `✔ Nothing to fix found.` and lists what it checked. If some
reads failed, it says `▲ Nothing found in what could be read` instead: no all-clear while part of
the account is unknown.

### The Cost tab

Cost is read only when you ask. After `y`:

- **This month so far**, the days it covers, and **last month**, for the whole account, all
  regions;
- **one row per AWS service**, this month and last month, most costly first;
- when it was read. It is kept until you quit. `$` again reads it again, for another $0.01.

If the read fails, the tab says why in plain words when AWS says why: the login may not read cost
(it needs `ce:GetCostAndUsage`, often given only to billing roles), or Cost Explorer is not turned
on for the account.

## AWS calls

| Call | When | Cost | Asks first |
| --- | --- | --- | --- |
| `rds:DescribeDBInstances`, `rds:DescribeDBClusters` | on open and on `r` | free | no |
| `cloudformation:DescribeStacks` | on open and on `r` | free | no |
| `ecr:DescribeImageScanFindings` | on open and on `r`, one per ECR image on Home | free | no |
| `ce:GetCostAndUsage` | `$` or `enter` on the Cost tab, then `y`; one call | $0.01 | yes, every time |

Cost Explorer is always called in `us-east-1`. Its answer is for the whole account, whatever region
you are in. See [Permissions and costs](../permissions.md).

## Good to know

!!! note "Each cost read is billed"

    Every `y` makes one $0.01 call. The answer is kept per profile until you quit, so switching
    screens or tabs does not read it again. The copied `aws ce` command is billed too.

!!! tip "Risks come from what Home read"

    Services, and the images they run, come from Home's list. A service in another region or
    profile is not checked: switch with `:` first.

## Questions

### Why is a database marked production?

Its name, tags, or profile say production, or your config file says so. `:groups` shows how each
name was sorted.

### Why does it say no scan for an image?

ECR has no scan result for that image, often because scanning is off for its repository. Its
risks are unknown, not zero. Images outside ECR are not checked at all.

### Does `r` read cost again?

No. `r` reads the risks again, for free. Only `$` and `y` read cost.

### Why does the cost differ from my bill?

It is Cost Explorer's unblended cost, by AWS service, for this month so far. Credits, taxes, and
refunds show differently on the bill, and the newest day can be incomplete.

### Why is `enter` on a risk opening a service, not the database?

When a service on Home uses the database or image, `enter` opens that service, the first one
named under `Used by`. A risk nothing on Home uses opens its list instead, with it picked.
