# What needs my attention?

Use this at the start of the day, or when you take over an account: to see what is broken, what is
risky, and what it costs.

The examples are from the demo profiles `acme-main` and `acme-dev`.

## 1. Read Needs attention on Home

Pick a profile. **Needs attention** lists what is wrong, worst first. It is below the services,
or, on a window 120 columns or wider, to the right of the product grid. On a profile that holds
more than one environment, like `acme-main`, it also lists the worst risks:

```text
  Needs attention
  ◐ helpdesk-api-staging: deploy running (3m)
  ○ reports: paused
  ▲ helpdesk-db-staging: not encrypted at rest
    2 more on :risks
```

- **`✘`** failed, **`▲`** degraded, **`◐`** deploying, **`○`** paused: a service's
  [state](../reference/glossary.md#service-states). A paused service may be paused on purpose.
- **A red or yellow `▲`** on a database or stack is a high or medium risk. Home shows up to 3. The
  rest are on `:risks`.

On a profile with one environment, like `acme-dev`, Home lists only the services:

```text
  Needs attention
  ▲ helpdesk-api: 1 of 2 tasks running
  ✘ ledger-api: last deploy failed
```

`enter` on a service opens it. For a failed one, go on with
[Why did my deploy fail?](why-did-my-deploy-fail.md).

## 2. See every risk with `:risks`

Press `:`, type `risks`, and press `enter`. Risks lists what to fix, worst first, and how to fix the
one you are on:

```text
    LEVEL  KIND      WHAT                    RISK
  › HIGH   database  storefront-db-dev       open to the internet
    HIGH   image     storefront-api:b3168ad  2 critical, 11 high
    MED    image     ledger-api:e3c9aa1      4 high

  Fix: Turn off "Publicly accessible" on the database, so only apps inside its network can reach
  it. Check its security group too: it should not allow 0.0.0.0/0.
  Used by storefront-api, storefront-web · enter opens storefront-api
```

Some risks rate higher in production: an unencrypted database is medium in staging, high in
production. `enter` opens the first service it names. `c` copies the
commands that show the same data, to check it yourself.

## 3. See the cost with `$`

On Risks, press `$`. Binnacle asks first, because each read is billed:

```text
  Read cost? This makes one ce:GetCostAndUsage call, which AWS bills at $0.01. It reads this month
  so far and last month, by AWS service, for the whole account. The answer is kept until you quit.

  y read cost ($0.01) · n cancel · q quit
```

`y` reads it:

```text
  This month so far $35.02 (Dec 1–Dec 10) · last month $118.76

    AWS SERVICE                         THIS MONTH  LAST MONTH
    Amazon Relational Database Service      $18.40      $61.02
    Amazon Elastic Container Service         $9.75      $33.10
```

`:cost` opens the same tab. The answer is kept until you quit, so going back to it costs nothing
more. `$` again reads it again, for another $0.01.

## If you read the cost on a profile with several environments

Home's Needs attention then shows it too, in grey, with the time it was read:

```text
  $ this month so far $264.55 (read 20:54)
```

## If an image shows no risks

Risks reads the scan results of Amazon ECR. An image that was never scanned shows "No scan for 1
image, so its risks are unknown", not a clean result. Turn on scan on push in ECR.

## If Needs attention looks out of date

`r` on Home reads the services and the background data again, straight from AWS. Moving between
screens uses answers up to 10 seconds old, so it does not call AWS again for the same thing.

## See also

- [Home](../screens/home.md), [Risks and cost](../screens/risks-and-cost.md)
- [Costs](../concepts/costs.md), [Freshness](../concepts/freshness.md)
- [Permissions](../permissions.md): what each read needs, and what it costs
