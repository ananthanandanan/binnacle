# Questions

Questions people ask before they trust a tool with their AWS account, and the first things that
surprise them. Each screen's page has its own Questions section too.

## Safety

### Can Binnacle change anything in my account?

No. Every call it makes only reads. It has no key that creates, changes, deletes, restarts, or
deploys anything. [Permissions and costs](../permissions.md) lists every call, with a read-only
IAM policy that covers them.

### Does it ever show a secret's value?

No. Not on screen, in logs, or on disk. The [Wiring check](../screens/wiring-check.md) is the only
part that reads secret values at all. It asks first and lists the secrets it will read. It turns
each value into short fingerprints in memory, drops the value at once, and shows only the
fingerprints, to say whether two values are the same.

### Does it cost money?

Almost never. Most calls it makes are free. Two that AWS bills for ask first and say what they
cost:

- `$` reads cost from Cost Explorer, at $0.01 a call.
- `:secrets` lists Secrets Manager secret names, at about $0.05 per 10,000 calls.

The one exception is listing S3 buckets in the background, at about $0.000005 a call. Put
`buckets: false` in your [config file](../config.md) to turn it off. See
[Calls that cost money](../permissions.md#calls-that-cost-money).

### Does it send data anywhere?

No. It talks to AWS and nothing else. It has no server, no account, and no telemetry, and it
writes nothing to disk.

### Can I try it without an AWS account?

Yes: `binnacle --demo`. It shows made-up data, reads no AWS files, and makes no AWS calls. Every
screen works in it.

## Setup

### Do I need a config file?

Most setups don't. Binnacle sorts services into products and environments from their tags, their
names, their cluster's name, and the profile's name. Add a [`.binnacle.yaml`](../config.md) when
something lands in the wrong place, or when your team uses its own words.

### Which profile does it use?

`--profile NAME` if you give it, else `AWS_PROFILE`, else it shows a picker. See
[Flags and environment](flags.md).

### How do I log in?

The way you already do for the AWS CLI. Binnacle never logs in for you. When a login is missing or
old, Home says so and gives the command to run, like `aws sso login --profile acme-dev`. Run it in
another terminal, then press `r`. See [First run](../start/first-run.md#log-in).

### Which permissions do I need?

A screen that needs a call you are not allowed to make shows the error AWS gave, and the other
screens still work. [Permissions and costs](../permissions.md) has
the full policy, to give to whoever runs your AWS accounts.

## What it covers

### Which services does it show?

ECS services and App Runner services. Around them it reads CloudFormation stacks,
RDS databases, Cognito user pools, Amplify sites, S3 buckets, Secrets Manager secrets, and SSM
parameters, to show what each service is wired to.

### Can it look at several accounts?

One profile at a time, so one account at a time. Switch with `:` then the profile's name. A few
screens look across every profile: [Every environment](../screens/every-environment.md) (`e`), the
[Settings diff](../screens/settings-diff.md) (`d`), and same time in another environment on
[Logs](../screens/logs.md) (`t`).

### Several regions?

One region at a time. It comes from the profile, or from `AWS_REGION`. Pick another with `:` then
`region eu-central-1`. See [First run](../start/first-run.md#regions).

### Does it open the AWS console?

Not yet.

## Using it

### Is what I see live?

Close to it. Binnacle reads when you open a screen, and keeps answers for 10 seconds, so moving
between screens is quick. Press `r` to read again. [Logs](../screens/logs.md) reads new lines every
3 seconds, and [Deploy watch](../screens/deploy-watch.md) reads again every 5 seconds. Home does
not read again by itself.

### How do I find my way around?

`?` shows the keys of the screen you are on. `:` opens the palette, to jump to any service, list,
or profile by typing part of its name. `esc` goes back. `q` quits. See
[Keys you need everywhere](../start/first-run.md#keys-you-need-everywhere) and
[All keys](keys.md).

### What do the marks mean?

`●` is running or done, `◐` is in progress, `▲` needs a look, `✘` failed or is missing, and `○`
is paused or not started yet. The
[Glossary](glossary.md#marks) has every mark and colour.

### Does it work in a light terminal?

Yes. It asks the terminal for its background colour and picks colours to match.

### How big must my terminal be?

Every screen fits in 80 columns by 24 rows. A bigger window shows more.

## Something looks wrong

### A service is in the wrong environment

`:groups` shows how each service was sorted, and why. Fix it with a
[config file](../config.md#scenarios). See [Products and environments](../screens/groups.md).

### Home says it cannot look up the account

The login is missing or expired, the network is down, or the profile has no working login. Home
says which, and the command that fixes it. See [First run](../start/first-run.md#log-in).

### A screen is empty

It may hold nothing in this profile and region: check the region in the top bar. If a read
failed, the screen shows the error AWS gave, and `r` tries again.

### Where do I ask a question or report a bug?

In [GitHub Discussions](https://github.com/ananthanandanan/binnacle/discussions): a bug or
question in Q&A, an idea in Ideas. A security problem goes by the
[security policy](https://github.com/ananthanandanan/binnacle/security/policy), not in public.
