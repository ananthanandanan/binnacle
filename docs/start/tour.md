# A 5-minute tour

This tour runs on made-up data, so you can press anything:

```bash
binnacle --demo
```

The demo has five profiles. `acme-dev`, `acme-staging`, and `acme-prod` hold one environment
each; `acme-main` holds staging and production in one account; `acme-sandbox` shows an expired
login. Nothing here calls AWS.

## 1. Pick a profile

`enter` picks `acme-dev`. **Home** lists its services:

```
  Services (4)

                SERVICE         WHERE         TASKS  DEPLOYED  VERSION
  › ▲ degraded  helpdesk-api    ECS acme-dev  1/2    5h ago    3e23a0e
    ✘ failed    ledger-api      ECS acme-dev  0/1    40m ago   e3c9aa1
    ● ok        storefront-api  ECS acme-dev  1/1    20m ago   b3168ad
    ● ok        storefront-web  App Runner    –      3h ago    af31a29

  Needs attention
  ▲ helpdesk-api: 1 of 2 tasks running
  ✘ ledger-api: last deploy failed
```

The top bar names the profile, account, and region, and a green `DEV` badge says which environment
this is. `VERSION` is the image tag, which is often the commit the image was built from.

## 2. Ask what the marks mean

Press `?`. Every screen lists its keys there. Press `m` for what each mark means (`●` fine, `◐`
in progress, `▲` needs a look, `✘` failed, `○` paused), then `esc` to close.

## 3. Open the failed service

Move to `ledger-api` with `↓` and press `enter`. The **Service** screen shows why the deploy
failed, in AWS's words:

```
 Deploys
   ✘ now  ledger-api:19  failed  0/1 tasks  started 40m ago
       ECS deployment circuit breaker: tasks failed to start.
```

On the left, the product's column lists what belongs with it: its database, its stacks, and its
secrets. Scroll down for its containers, roles, recent events, and, at the end, **Command behind
this**: the AWS CLI commands that read the same data. `c` copies them.

## 4. See why the tasks stopped

Press `t`. **Tasks** lists each recent task and why it stopped:

```
  Task 28efa1d4e921efe79c8fd6fe7627bac0
  Stopped: Essential container in task exited (EssentialContainerExited)
    app: stopped, exit code 1
```

## 5. Read the logs

Press `l` for that task's logs. Lines are colored by level. Move to an `ERROR` line: below the
list, Binnacle shows the whole line and its request. Press `r` to show every line of that request,
`/` to filter, and `f` to stop or start following new lines. `esc` goes back.

## 6. Compare with staging

Back on the Service screen, press `d`. Binnacle offers the same service in another profile; press
`enter` on `ledger-api` in `acme-staging`. The **Settings diff** lines up both services' settings:

```
    NAME                      ACME-DEV                  ACME-STAGING              RESULT
  › LEDGER_SIGNING_KEY        hidden · fp 271b          secret ledger/staging     ! secret / plain
    DEBUG_TOOLBAR             –                         on                        ▶ right only
    SEED_DATA                 true                      –                         ◀ left only
    WEBHOOK_SECRET            hidden · fp b1e8          hidden · fp b7d9          ≠ different
```

Values that look secret are never shown. `hidden · fp 271b` is a short fingerprint: two equal
fingerprints mean equal values, so you can tell "same" from "different" without seeing either.

## 7. Check the secrets (the Wiring check)

Press `v`. Binnacle lists the secrets it would read, says what AWS bills for that, and waits:

```
  Read 2 secrets (1 in acme-dev, 1 in acme-staging) to check 6 settings?
    acme-dev      secretsmanager get-secret-value  ledger/dev
    acme-staging  secretsmanager get-secret-value  ledger/staging
  AWS bills each Secrets Manager read: about $0.05 per 10,000; this is 2.
  Values are never shown or saved. Only fingerprints are kept.
  y read · n cancel · q quit
```

Press `y`. Now each secret setting says whether its value matches, and `✘ key missing` marks a
key the service asks for that its secret does not have. That is the kind of thing that fails a
deploy.

## 8. Jump anywhere

Press `esc` twice to get back to Home. Press `:` and type `risks`, then `enter`. The **palette**
jumps to any service, list, profile, or region by a few letters.

**Risks** lists what to fix, worst first, and how:

```
    LEVEL  KIND      WHAT                    RISK
  › HIGH   database  storefront-db-dev       open to the internet
    HIGH   image     storefront-api:b3168ad  2 critical, 11 high
    MED    image     ledger-api:e3c9aa1      4 high
  Fix: Turn off "Publicly accessible" on the database, so only apps inside its network can reach
  it. Check its security group too: it should not allow 0.0.0.0/0.
```

`tab` switches to **Cost**. Reading cost is billed ($0.01 a call), so it asks first.

## 9. See who changed what

`:` then `changes`. **Who changed what** lists CloudTrail's write actions, newest first, with who
did each:

```
    WHEN  WHO         ACTION                  RESOURCE
  › 4m    maya.chen   UpdateService           ledger-api
    6m    maya.chen   RegisterTaskDefinition  ledger-api:18
    3h    sam.okafor  PutSecretValue          storefront/dev ⚑ 2 services
    26h   priya.n     ✘ UpdateService         helpdesk-api
```

`⚑ 2 services` marks a secret that more than one service reads: change it and both change.
`enter` shows the full event.

## 10. Every environment at once

`:` then `profile acme-main`. This profile holds staging and production, so Home opens on the
**grid**: a row for each product, a column for each environment.

```
    PRODUCT     ▸ STAGING                                     PRODUCTION
  › helpdesk    ▸ ◐ api 0/1 ● db +3        049b154 deploying  ● api 2/2 ● db +3        7d8242f 14d
    ledger        ● web ● db               974fe00 5h         ● worker 1/1 ● web ● db  af5d7e6 3d
    storefront    ● api 1/1 ● web ● db +2  298c84d 2h         ● api 2/2 ● web ● db +2  576f4c4 11d
```

`←` `→` pick an environment, `enter` opens it, and `tab` switches to the plain list. Production
is always red.

Press `q` to quit. Next, point it at a real profile: [First run](first-run.md).
