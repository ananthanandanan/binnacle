# Tasks

An ECS service's tasks: the ones running or starting now, and the ones that stopped in about the
last hour, with why each stopped and each container's exit code.

## Get here and back

- `t` on the Service screen of an ECS service.
- `t` on Deploy watch.

`esc` goes back to where you came from: the Service screen, or Deploy watch, which then reads the
deploy again.

App Runner does not show its instances, so `t` on an App Runner service only says so.

## What it looks like

```text
 binnacle DEMO (made-up data) · profile acme-dev · account 123456789012 · region eu-west-1      DEV

  ledger-api › tasks · 0 running or starting · 3 stopped recently

    TASK      STATUS   HEALTH   WHEN             VERSION
  › 28efa1d4  stopped  unknown  stopped 4m ago   ledger-api:19
    10f320c9  stopped  unknown  stopped 16m ago  ledger-api:19
    99c16711  stopped  unknown  stopped 28m ago  ledger-api:19

  Task 28efa1d4e921efe79c8fd6fe7627bac0
  Stopped: Essential container in task exited (EssentialContainerExited)
    app: stopped, exit code 1

  ↑↓ move · l logs of this task · r refresh · esc back · ? help · q quit
```

## Keys

<!-- keys: Tasks -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move between tasks |
| `g` `G` | first, last task |
| `l` | read this task's logs (a stopped task: a minute before it started to a minute after it stopped) |
| `r` | read the tasks again from AWS |
| `esc` | back to the Service screen |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

### The list

Tasks that are running or starting come first, then stopped ones, newest first. At most 10
stopped tasks show.

| Column | Means |
| --- | --- |
| `TASK` | the first 8 characters of the task ID, as the ECS console shows them |
| `STATUS` | `running` (green); `stopping` (amber): ECS asked it to stop; `provisioning`, `pending`, `activating` (amber): starting; `stopped` in red when it stopped because of a problem, grey when a deploy or scaling replaced it |
| `HEALTH` | the container health check's answer: `healthy`, `unhealthy`, or `unknown` when the task has no health check or has not been checked yet; `–` when ECS gives none |
| `WHEN` | `started 5m ago`, or for a stopped task `stopped 4m ago` |
| `VERSION` | the task definition and revision it runs, like `ledger-api:19` |

A stopped task counts as stopped **because of a problem** when it failed to start, an essential
container exited, a health check failed, or a container exited with a code other than 0.

### The picked task

Under the list, the picked task in full:

- **`Stopped:`** AWS's reason and its code in brackets, like `(EssentialContainerExited)` or
  `(TaskFailedToStart)`. It is red for a problem, grey for a normal stop. `no reason given` when
  AWS gives none.
- **One line per container:** its status, its exit code once it has one, its health, and AWS's
  reason for it, if any. Exit code `1` or another non-zero code means the app itself stopped with
  an error: its logs say why.

## AWS calls

| Call | When | Cost | Asks first |
| --- | --- | --- | --- |
| `ecs:ListTasks` | on open and on `r`: once for running tasks, once for stopped ones | free | no |
| `ecs:DescribeTasks` | on open and on `r`, for the tasks listed | free | no |
| `logs:FilterLogEvents` | `l`, for the picked task's logs | no per-call price listed by AWS | no |

See [Permissions and costs](../permissions.md).

## Good to know

!!! note "ECS forgets stopped tasks after about an hour"

    A task that stopped longer ago than that is gone from ECS, so it is gone from this list too.
    If a service keeps failing, its newest stopped tasks are always here; for older ones, read
    the service's logs with a longer range.

!!! tip "From a failed deploy to the error in three keys"

    On the Service screen of a failed service, `t` shows the stopped tasks and their exit codes,
    and `l` on one opens exactly that task's logs, from a minute before it started to a minute
    after it stopped. The error is usually in the last lines.

## Questions

### Why is the list empty?

No task is running and none stopped in about the last hour. A service scaled to 0 has no tasks;
its state on Home is `paused`.

### Why does `l` say one task's logs cannot be picked out?

The service's log streams are not named by task. ECS's `awslogs` log driver names each stream
`prefix/container/task-id`; with another setup, read the whole service's logs with `l` on the
Service screen instead.

### What do exit codes mean?

`0` means the container ended on its own, without an error. `1` and most other codes mean the app
stopped with an error. `137` usually means it was killed, often for using more memory than it was
given. `139` means it crashed.

### Why is the task stopped in grey, not red?

It stopped for a normal reason: a deploy replaced it with a new version, or the service scaled
in. Nothing went wrong.
