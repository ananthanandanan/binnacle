# Who changed what?

Use this when something broke and you want to know who touched it last, and what else changed
around the same time.

Binnacle reads AWS CloudTrail: the account's own record of every change. The examples are from the
demo profile `acme-dev`.

## 1. See the changes to one service with `h`

On the Service screen, press `h`. It lists the changes CloudTrail names this service in:

```text
  Changes to ledger-api · 1

    WHEN  WHO        ACTION         RESOURCE
  › 4m    maya.chen  UpdateService  ledger-api

  maya.chen@acme.example · 4m ago · ecs · eu-west-1 · role AWSReservedSSO_Developer_3f2a
  That is all CloudTrail has.
```

The line under the table says more about the row you are on: who, through which role, and from
which AWS service. `esc` goes back to the service.

## 2. See every change in the account with `:changes`

Press `:`, type `changes`, and press `enter`. It lists changes only, newest first. Reads are left
out:

```text
    WHEN  WHO         ACTION                  RESOURCE
  › 4m    maya.chen   UpdateService           ledger-api
    6m    maya.chen   RegisterTaskDefinition  ledger-api:18
    25m   ci-deploy   UpdateService           storefront-api
    3h    sam.okafor  PutSecretValue          storefront/dev ⚑ 2 services
    26h   priya.n     ✘ UpdateService         helpdesk-api
```

`AWS (ecs)` in WHO means AWS made the change itself, for example a deploy registering new tasks.

## 3. Read further back with `n`

CloudTrail answers one page at a time. When there is more, the screen says so. Press `n`, or move
past the last row, to read the next page. It reads one page at a time, which keeps well under
CloudTrail's limit of 2 calls a second.

## 4. Narrow it with `/`

`/` filters the rows already read, by who, the action, its AWS service, the role, or a resource
name. Type `sam` for one person, or `Secret` for secret changes. `enter` keeps the filter. `esc`
while you type clears it.

## 5. Open the full event with `enter`

```text
  PutSecretValue · secretsmanager.amazonaws.com · worked

  When      2026-12-11 17:51:07 UTC (3h ago)
  Who       sam.okafor@acme.example · login
  Role      AWSReservedSSO_Admin_9c1d
  Resource  arn:aws:secretsmanager:eu-west-1:123456789012:secret:storefront/dev-Dv1a2B · ...
  Secret    ⚑ Shared secret: used by storefront-api, storefront-web. Check each of them.

  Request fields · names only; values are hidden
    clientRequestToken ·····
    secretId ·····
```

The request's field names show, never their values. The command at the bottom prints the whole
event, values included, if you run it yourself.

## If you see `⚑`

`⚑ 2 services` marks a change to a secret that more than one service on Home reads. All of them get
the new value at their next deploy. Check each one. `v` on each Service screen tells you whether
every key it asks for is still there.

## If an action is red

- **`✘` and red**: the call failed. AWS said no, so nothing changed. The full event says why.
- **Red, with no `✘`**: the change was to something in production, on a profile that holds other
  environments too. On a profile that is all production, the title says `production` instead, and
  only failed calls are red.

## If a change is missing

- New events take 5 to 15 minutes to reach CloudTrail.
- Only this region's events show, plus global ones like IAM. Switch region with `:` then `region` and its
  name.
- CloudTrail keeps the last 90 days.
- `h` finds an event only when CloudTrail names the service in it. A change to the service's
  secret or stack is under that name: use `:changes` and `/`.

## See also

- [Who changed what](../screens/who-changed-what.md) for every key and column
- [Permissions](../permissions.md): `cloudtrail:LookupEvents`
- [Secrets and fingerprints](../concepts/secrets-and-fingerprints.md)
