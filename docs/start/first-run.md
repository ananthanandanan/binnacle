# First run

Binnacle uses the AWS profiles you already have. It does not log you in and it does not store
anything: it reads `~/.aws/config` and `~/.aws/credentials`, and the AWS SDK does the rest, as it
does for the AWS CLI.

!!! tip "Look around first"

    `binnacle --demo` shows five made-up profiles and makes no AWS calls. The
    [tour](tour.md) uses it.

## Pick a profile

Run `binnacle`. It lists your profiles, `default` first, then by name:

```
 binnacle · no profile picked yet
   Pick an AWS profile

  3 profiles

│ default
│ keys · us-east-1

  acme-dev
  SSO · eu-west-1

  acme-prod
  role · no region set
```

Under each name: how the profile logs in, and its region.

| Login | Means |
| --- | --- |
| `SSO` | IAM Identity Center (`sso_session` or `sso_start_url`) |
| `role` | assumes a role (`role_arn`) |
| `keys` | access keys in the credentials file |
| `process` | a `credential_process` command |
| `no login set` | none of these. AWS will most likely refuse it. |

`↑` `↓` move, `/` filters, `enter` picks, `q` quits.

To skip the list, name the profile:

```bash
binnacle --profile acme-dev
AWS_PROFILE=acme-dev binnacle
```

`--profile` wins over `AWS_PROFILE`. A name that is not in your files stops with the names it did
find. Once Binnacle is running, `esc` on Home goes back to the list, and `:` then
`profile acme-prod` switches without it.

Profiles come from `[profile NAME]` and `[default]` in the config file, and `[NAME]` in the
credentials file. `AWS_CONFIG_FILE` and `AWS_SHARED_CREDENTIALS_FILE` point to other files, as in
the AWS CLI.

## Log in

Binnacle never logs in for you. If a login is missing or old, Home says what went wrong and the
command that fixes it. Run it in another terminal, then press `r`:

```
  Your SSO login has expired or is missing.

  To fix it, run this in another terminal:

      aws sso login --profile acme-dev

  Details: ...
```

| Message | What to do |
| --- | --- |
| Your SSO login has expired or is missing | `aws sso login --profile NAME` |
| The session token for this profile has expired | get new keys or a new session the way you usually do |
| AWS did not accept this profile's login | the keys or role are wrong, or no longer allowed |
| This profile has no working login | set one up: `aws configure sso --profile NAME` |
| AWS did not answer in time. Check your network | Binnacle waits 15 seconds; check your network or VPN |

## Regions

Binnacle looks at one region at a time. It is shown in the top bar, and it comes from:

1. a region you picked with `:` then `region eu-central-1` (for this profile, until you pick
   another profile);
2. `AWS_REGION`, or else `AWS_DEFAULT_REGION`, if set, for every profile, as in the AWS CLI;
3. the profile's `region`;
4. `us-east-1`, when none of these is set. The top bar then says `no region set`.

## What it reads when you start

Before you pick a profile, nothing: no AWS call at all. After you pick one:

1. `sts:GetCallerIdentity`, to show the account. It needs no permission.
2. Your ECS and App Runner services, for Home.
3. In the background, the rest of Home: databases, CloudFormation stacks, Cognito user pools,
   Amplify sites, and S3 buckets. They fill in the grid and the product column, and are read once
   per profile and region.

All of these are free except listing S3 buckets, which AWS bills at about $0.000005 a call. To
turn it off, put `buckets: false` in your [config file](../config.md). Every other call that AWS
bills for asks first and says what it costs. [Permissions and costs](../permissions.md) lists every
call, and gives a read-only IAM policy that covers them.

## A config file is optional

Binnacle sorts your services into products and environments from their tags and names. Most
setups need no config. If something lands in the wrong environment, see
[the config file](../config.md). It is read from `--config FILE`, else `./.binnacle.yaml`, else
`~/.binnacle.yaml`.

## Keys you need everywhere

| Key | Does |
| --- | --- |
| `?` | the keys for this screen; `m` there explains every mark |
| `:` | jump to a service, profile, region, or list |
| `esc` | back |
| `q` | quit (`ctrl+c` also works) |

Next: [a 5-minute tour](tour.md).
