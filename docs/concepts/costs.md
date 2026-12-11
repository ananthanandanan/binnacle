# Costs

Which Binnacle calls cost money, what they cost, and why it asks before each one.

Almost every AWS call Binnacle makes is free. A few are billed by AWS, at fractions of a cent.
Binnacle asks before each of those, with a note on what it costs, so a key press never spends money
you did not mean to spend.

## The rule

**A call that costs money runs only after you say yes.** The question names the call and its
price, and waits for `y`. Any other key reads nothing.

There is one exception, below: the background bucket list.

## What is billed

Prices are AWS's list prices in us-east-1. Check AWS's pricing pages for your region.

| What you do | The call | Price | How it asks |
| --- | --- | --- | --- |
| Read cost: `$` on Risks and cost, then `y` | `ce:GetCostAndUsage` | $0.01 a call | every time |
| Wiring check: `v`, then `y` | `secretsmanager:GetSecretValue`, one per secret | $0.05 per 10,000 calls | every time, with the list of secrets |
| List secrets: `:secrets`, or a product's secrets row | `secretsmanager:ListSecrets`, one per 100 secrets | $0.05 per 10,000 calls | once per profile and region, until you quit |
| Background read on Home and Service | `s3:ListBuckets` | about $0.000005 a call | does not ask; see below |

The Wiring check can also make AWS call `kms:Decrypt` for you, for secrets under your own KMS key
($0.03 per 10,000 after 20,000 free a month). That is part of the same `y`.

A typical session costs a fraction of a cent. A cost read is the most expensive thing Binnacle
does, at one cent.

## Reading cost

The Cost tab on [Risks and cost](../screens/risks-and-cost.md) shows this month so far and last
month, for the whole account across all regions, with one row per AWS service.

- It is read only when you ask: `$`, then `y`.
- One read is one call, $0.01.
- The answer is kept for that profile until you quit. Moving between screens or tabs does not read
  it again. `$` again does, for another cent.
- After a read, Home's Needs attention shows this month's cost with a grey `$`.

Cost Explorer is always called in `us-east-1`, whatever region you are in. It needs
`ce:GetCostAndUsage`, which is often given only to billing roles, and Cost Explorer must be turned
on for the account once, in the Billing console.

The numbers are AWS's: unblended cost, by service, by month. Binnacle does not estimate, forecast,
or split cost by product.

## The one call that does not ask

To show each product's files and sites, Binnacle lists the account's S3 buckets in the background,
once per profile and region, and again on `r`. AWS bills it as an S3 list request: about $0.000005
a call. That is a dollar for every 200,000 calls.

A question for that would cost you more time than the call costs money, so it runs on its own. It
is listed on [Permissions and costs](../permissions.md), and you can turn it off:

```yaml
# .binnacle.yaml
buckets: false
```

Buckets then come only from a product's stacks, which is free.

## What is free

Everything else, including:

- listing services, tasks, stacks, databases, logins, and sites;
- reading logs (`logs:FilterLogEvents` has no per-call price on AWS's CloudWatch pricing page);
- who changed what (CloudTrail's event history);
- the risks (`rds`, `cloudformation`, and `ecr` reads);
- stack exports and imports, used to link databases.

The full list of calls, by screen, is on [Permissions and costs](../permissions.md).

## Copied commands

Most screens can copy the AWS CLI commands behind them with `c`. A copied command costs what the
call costs: the `aws ce get-cost-and-usage` command from the Cost tab is billed $0.01 each time
you run it.

## Keeping it that way

New code in Binnacle must not add another billed call that runs without asking. A billed call goes
in the cost table on [Permissions and costs](../permissions.md), and asks first.

## See also

- [Permissions and costs](../permissions.md): every call, the policy, and the billed calls.
- [Risks and cost](../screens/risks-and-cost.md): the Cost tab.
- [Wiring check](../screens/wiring-check.md): what `v` reads, and what it costs.
- [Read only](read-only.md): what Binnacle never does.
