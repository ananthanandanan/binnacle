# How do I move around fast?

Use this once you know the screens, to go straight to a service, a list, a profile, or a region
without stepping through menus.

The examples are from the demo profile `acme-dev`.

## 1. Open the palette with `:`

Press `:` on any screen after the profile picker. The palette lists everything you can go to:

```text
  : ▌
  › home                     the service list
    stacks                   CloudFormation stacks and their status
    databases                RDS databases and who uses them
    secrets                  secret names and who uses them; never values
    changes                  who changed what: CloudTrail's write actions
    risks                    what to fix: open databases, failed stacks, scans
    cost                     cost by AWS service; $0.01 a read, asks first
    groups                   how services are sorted into products and environments
    service helpdesk-api     ECS · acme-dev
    service ledger-api       ECS · acme-dev
    profile acme-staging     SSO · eu-west-1
```

## 2. Type a few letters, then `enter`

Type part of a name. The list narrows as you type:

```text
  : led▌
  › service ledger-api   ECS · acme-dev

  enter go · ↑↓ move · tab fill in · esc close
```

`enter` goes to the highlighted item. `↑` and `↓` move. `tab` fills in the item, so you can type
more after it. `esc` closes the palette.

`:` works in help too: it closes help and opens the palette.

## 3. Switch profile or region

- **Profile**: type `profile` or part of its name, like `staging`. Home opens on that profile.
- **Region**: type `region` and its name, like `region eu-west-2`. Binnacle looks at the same
  profile in that region, and the top bar says which. A region it does not list can be typed in
  full. Pick the profile's own region to go back.

```text
 binnacle DEMO (made-up data) · profile acme-dev · account 123456789012 · region eu-west-2      DEV

  Services (0)
    No ECS or App Runner services in this region.
```

If the profile's login has run out, Binnacle says so and gives the command to log in again:

```text
  Your SSO login has expired or is missing.

  To fix it, run this in another terminal:

      aws sso login --profile acme-sandbox

  r try again · esc pick another profile · q quit
```

## 4. Go back with `esc`

`esc` goes back to where you came from, as it was: from a service to the list you opened it from,
from logs to the service, from the full event to the list of changes. On Home, `esc` goes back to
the profile picker. `q` quits.

## 5. Read again with `r`

Binnacle keeps each AWS answer for 10 seconds, so going back and forth between screens is quick
and does not call AWS again. `r` reads straight from AWS:

- on Home, the services and the background data: stacks, databases, and the rest;
- on a Service screen, that service;
- on most other screens, what that screen shows. On Logs, `r` shows one request instead.

An answer that failed is never kept, so after `aws sso login`, `r` tries again at once.

## If you don't know a key

`?` shows the keys for the screen you are on, and what the marks mean. The keys line at the bottom
shows the most used ones. Every key is on the [Keys](../reference/keys.md) page.

## If `enter` opened only one service

A row that names several services, like a database or a risk, opens the first. Go to the others
from the palette, with `:` and part of their name.

## See also

- [The palette and help](../screens/palette-and-help.md), [Home](../screens/home.md)
- [Keys](../reference/keys.md), [Log in](../start/first-run.md#log-in)
- [Freshness](../concepts/freshness.md)
