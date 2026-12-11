# Why did my deploy fail?

Use this when a service shows `✘ failed` or `▲ degraded` on Home, or a deploy never finishes.

The example is `ledger-api` in the demo profile `acme-dev`, whose last deploy failed.

## 1. Find it on Home

Pick the profile. Home lists each service with its state, and **Needs attention** names the ones
in trouble:

```text
                SERVICE         WHERE         TASKS  DEPLOYED  VERSION
  › ▲ degraded  helpdesk-api    ECS acme-dev  1/2    5h ago    3e23a0e
    ✘ failed    ledger-api      ECS acme-dev  0/1    40m ago   e3c9aa1
    ● ok        storefront-api  ECS acme-dev  1/1    20m ago   b3168ad

  Needs attention
  ▲ helpdesk-api: 1 of 2 tasks running
  ✘ ledger-api: last deploy failed
```

`0/1` under TASKS means no task is running of the one it wants. Move to the service and press
`enter`.

## 2. Read the Service screen

The **Deploys** section gives AWS's own reason, and **Links** says whether the stack behind it
failed too:

```text
 Links
   Stack     ledger-dev · update rollback complete · changed 40m ago
             Why: The following resource(s) failed to update:
             [LedgerApiService].

 Deploys
   ✘ now  ledger-api:19  failed  0/1 tasks  started 40m ago
       ECS deployment circuit breaker: tasks failed to start.
```

`ledger-api:19` is the task definition the deploy tried to start. "Tasks failed to start" means
ECS gave up after new tasks kept stopping. Scroll down to **Recent events** for ECS's messages,
newest first.

## 3. Watch the deploy with `w`

`w` lines up the steps of the deploy, and which one broke:

```text
  ✘ The deploy of ledger-api:19 failed 30m ago

    ✔ New version    ledger-api:19 · image e3c9aa1
    ✘ New tasks      0 of 1 running, 3 failed
    ✘ Health checks  no targets yet
    ✔ Old version    none left running
    ✘ Finished       failed after 10m: ECS deployment circuit breaker: tasks failed to start.
```

Here the image was found, but the new tasks did not stay up, so the load balancer never had
anything to check. While a deploy is still running, this screen reads it again every 5 seconds.
`esc` goes back to the Service screen, which reads the service again if the deploy moved on.

## 4. See why the tasks stopped with `t`

```text
    TASK      STATUS   HEALTH   WHEN             VERSION
  › 28efa1d4  stopped  unknown  stopped 4m ago   ledger-api:19
    10f320c9  stopped  unknown  stopped 16m ago  ledger-api:19

  Task 28efa1d4e921efe79c8fd6fe7627bac0
  Stopped: Essential container in task exited (EssentialContainerExited)
    app: stopped, exit code 1
```

ECS keeps stopped tasks for about an hour. `exit code 1` means the app itself quit with an error:
the logs say why.

## 5. Read that task's logs with `l`

`l` on a stopped task opens its own logs, from a minute before it started to a minute after it
stopped. Look for `ERROR` lines near the end, or press `/` and type `error`. See
[Find errors in the logs](find-errors-in-logs.md).

## If the logs show a missing setting

A task often stops at once because a secret lacks a key it asks for. Press `v` on the Service
screen. It lists the secrets it would read, says what AWS bills for them, and waits for `y`:

```text
  ✘ NEW_FEATURE_KEY  key not in ledger/staging → no new task will start
    3 of 4 keys found (read 1 secret; values are never shown)
```

Add the key to the secret, then deploy again. Only fingerprints of the values are kept, never the
values. See the [Wiring check](../screens/wiring-check.md).

## If tasks run but health checks fail

`w` shows `Health checks` failing while `New tasks` is running. The app starts, but does not
answer the load balancer's health check: check its port and health path against the target
group's.

## If there are no tasks at all

- **App Runner** services have no tasks or Deploy watch. The Service screen's events and `l` are
  what you have.
- **ECS scaled to 0** shows `○ paused` and `0/0`: nothing is meant to run.

## See also

- [Home](../screens/home.md), [Service](../screens/service.md),
  [Deploy watch](../screens/deploy-watch.md), [Tasks](../screens/tasks.md),
  [Logs](../screens/logs.md)
- [The Wiring check](../screens/wiring-check.md)
- [Who changed what](who-changed-what.md): who started the deploy, and what else changed
