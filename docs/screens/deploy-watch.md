# Deploy watch

One ECS deploy, step by step, as it happens: the new version, its tasks starting, the load
balancer's health checks, the old version stopping, and done or failed, with AWS's reason. It
reads again every 5 seconds until the deploy ends.

## Get here and back

- `w` on the Service screen of an ECS service.

`esc` goes back to the Service screen. If the watch saw a deploy going on, the Service screen is
read again, so it shows the new version. `l` (logs) and `t` (tasks) open from here, and `esc` there
comes back here and reads the deploy again.

Deploy watch is for ECS services. On an App Runner service, `w` only says so.

## What it looks like

While a deploy goes on:

```text
 binnacle DEMO · profile acme-staging · account 234567890123 · region eu-west-1             STAGING

  ledger-api › deploy watch  reads again every 5s

  ◐ Rolling out ledger-api:18 for 3m

    ✔ New version    ledger-api:18 · image ef00acb · replacing ledger-api:17 (e6aea4e)
    ✔ New tasks      1 of 1 running
    ◐ Health checks  1 checking
    ◐ Old version    ledger-api:17 still runs 1 task
    ◐ Finished       going for 3m

  Load balancer targets · ledger-api-tg
    10.0.1.20:8080  healthy  task 3f2a1b9c  ledger-api:17

  Recent events
    1m    has started 1 tasks: (task 9f3e1c2a).
    3m    has begun a deployment.

  Command behind this
    Run these to read the same data yourself. Binnacle never runs them.
      $ aws ecs describe-services --cluster acme-staging --services ledger-api --profile
        acme-staging
      $ aws ecs list-tasks --cluster acme-staging --service-name ledger-api --desired-status
        RUNNING --profile acme-staging
      $ aws elbv2 describe-target-health --target-group-arn
        arn:aws:elasticloadbalancing:eu-west-1:234567890123:targetgroup/ledger-api-tg/0a1b2c3d4e5f
        6a7b --profile acme-staging

  l logs · t tasks · c copy commands · r read now · esc back · ? help · q quit
```

And when it is over:

```text
  ledger-api › deploy watch  not reading again; r reads now

  ✔ No deploy going on. The last one, ledger-api:18, finished 3s ago.

    ✔ New version    ledger-api:18 · image ef00acb
    ✔ New tasks      1 of 1 running
    ✔ Health checks  1 healthy
    ✔ Old version    none left running
    ✔ Finished       took 3m
```

## Keys

<!-- keys: Deploy watch -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | scroll |
| `l` | read this service's logs |
| `t` | see its tasks |
| `c` | copy the commands under "Command behind this" |
| `r` | read the deploy again now |
| `esc` | back to the Service screen |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

### The title and the headline

Next to the title: `reads again every 5s` while the deploy goes on, `not reading again; r reads
now` once it is over.

The headline says where the deploy is:

- `◐ Rolling out ledger-api:18 for 3m`: going on, and for how long.
- `✘ The deploy of ledger-api:18 failed 2m ago`: it failed. The `Finished` step gives AWS's
  reason.
- `✔ No deploy going on. The last one, ledger-api:18, finished 3s ago.`: nothing to watch; the
  steps are the last deploy's.
- `▲ No deploy going on. ... Something is wrong now:`: the last deploy ended, but a step below
  failed since, like tasks that keep stopping.
- `ECS reports no deploy for this service.`

### The steps

Each step has a [mark](../reference/glossary.md#marks): `✔` done, `◐` going on, `✘` failed, `○`
not reached yet, `–` skipped.

| Step | Says |
| --- | --- |
| **New version** | the task definition being rolled out, its image tag, and what it replaces |
| **New tasks** | how many of the new version's tasks run, of how many wanted, and how many are starting or failed |
| **Health checks** | how the load balancer sees the new tasks: healthy, checking, unhealthy, draining. Skipped (`–`) with no load balancer, since then ECS checks only the containers; or when the targets cannot be read, with why |
| **Old version** | the version being replaced, and how many of its tasks still run, then `none left running` |
| **Finished** | `going for 3m`, `took 3m`, or `failed after 3m:` and AWS's reason |

A service without ECS's deployment circuit breaker reports no rollout state. Binnacle then calls a
deploy done when only the new version is left, with all its tasks running.

### Load balancer targets

Each target in the service's target groups: its address and port, its state (`healthy` green,
`checking` amber, `unhealthy` red, others grey), and the task and version behind it. When a target
is not healthy, the load balancer's reason shows under it. This section shows only when the
service is behind a load balancer.

### Recent events and Command behind this

ECS's own messages, newest first, then the AWS CLI commands that read the same data. `c` copies
them.

## AWS calls

All free, and none asks first. They run on open, then every 5 seconds while the deploy goes on,
and on `r`.

| Call | Reads |
| --- | --- |
| `ecs:DescribeServices` | the deploys and events |
| `ecs:DescribeTaskDefinition` | each version's image, once per version |
| `ecs:ListTasks`, `ecs:DescribeTasks` | the tasks ECS wants running, to match them with targets |
| `elasticloadbalancing:DescribeTargetHealth` | each target group's targets, once per group |

See [Permissions and costs](../permissions.md).

## Good to know

!!! note "Reading stops when the deploy ends"

    Once the deploy is done or failed, the screen stops reading. A new deploy that starts after
    that shows only when you press `r`. If one read fails, the last answer stays on screen, the
    error shows under it in red, and it tries again in 5 seconds.

!!! tip "Leave it open during a deploy"

    Start the deploy the usual way, then press `w`. It needs no permission beyond reading, and
    every call is free.

## Questions

### Why is Health checks skipped?

The service is not behind a load balancer, so only ECS checks its containers. Or Binnacle could
not read the targets: the step says why, often a missing
`elasticloadbalancing:DescribeTargetHealth` permission.

### Why does the Service screen still say deploying after I leave?

Leaving reads the service again only when the watch saw a deploy going on. If the deploy finished
before you opened the watch, press `r` on the Service screen.

### What does `▲ Something is wrong now` mean when no deploy is going on?

The last deploy finished, but a step failed since: most often, fewer tasks run than wanted because
they keep stopping. Press `t` to see why.

### Does it watch App Runner deploys?

Not yet. Deploy watch is for ECS services only.
