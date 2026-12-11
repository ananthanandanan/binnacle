# How do I find the errors in the logs?

Use this when a service answers with errors, or a task stopped and you want to know why.

The example is `ledger-api` in the demo profile `acme-dev`, whose calls to a payment provider time
out.

## 1. Open the logs with `l`

On the Service screen, press `l`. Logs opens on the last 15 minutes from every container of the
service, newest at the bottom, and follows new lines as they come:

```text
  ledger-api › logs · following · last 15m · 469 lines
    20:52:04  INFO   request_id=r-f6663165 POST /api/tickets started
    20:52:04  ERROR  request_id=r-f6663165 payment provider did not answer after 5000ms
    20:52:04  ERROR  request_id=r-f6663165 POST /api/tickets 502 5012ms
    20:52:08  INFO   request_id=r-fa6637b1 GET /api/products started
```

The line you are on opens in full below the list, with its container and task.

## 2. Keep only the errors with `/`

Press `/`, type `error`, and press `enter`. The title says how many lines are left:

```text
  ledger-api › logs · following · last 15m · filter: error (88 of 468)
    20:48:24  ERROR  request_id=r-60d7596d payment provider did not answer after 5000ms
    20:48:24  ERROR  request_id=r-60d7596d GET /api/products 502 5012ms
```

The filter ignores case. `esc` clears it.

## 3. Stop the lines moving with `f`

While it follows, new lines push the list up. `f` pauses it, so you can read. `f` again follows
from now. The title says `following` or `paused`.

## 4. Look further back with `[` and `]`

`]` reads a longer range: 15 minutes, then 1 hour, then 24 hours. `[` goes back to a shorter one.
A new range reads again, and drops the filter.

## 5. See one whole request with `r`

On a line with a request id, `r` shows every line of that request, and nothing else:

```text
  ledger-api › logs · following · last 15m · request r-fa6637b1 (3 of 467)
    20:52:08  INFO   request_id=r-fa6637b1 GET /api/products started
  ▸ 20:52:08  ERROR  request_id=r-fa6637b1 payment provider did not answer after 5000ms
    20:52:08  ERROR  request_id=r-fa6637b1 GET /api/products 502 5012ms
```

Here the request started, waited 5 seconds on the payment provider, and answered `502`. `esc`
shows every line again.

## 6. Check another environment at the same time with `t`

`t` opens the same app's logs in another environment, around the time of the line you are on.
When there are several, it asks which:

```text
  Same time (20:52:24) in which environment?
  › 1  acme-staging  profile acme-staging · ledger-api
    2  acme-prod  profile acme-prod · ledger-api
```

It shows 10 minutes either side of that time. If staging shows the same errors, the payment
provider is down for everyone. If not, look at what differs, with `d`. `t` again goes to the next
environment, and `esc` back to where you started.

## 7. Take a line with you

- `y` copies the line you are on.
- `c` copies the `aws logs` command that reads the same lines, for a ticket or your own terminal.

If your terminal blocks copying, select the text instead.

## If you came from a stopped task

`l` on [Tasks](../screens/tasks.md) shows that task's logs only, from a minute before it started
to a minute after it stopped. That range is fixed, so `f` and `[ ]` are not offered. Look at the
last lines: an app that exits with code 1 usually says why in its last lines.

## If there are no lines

- The service may send its logs outside CloudWatch. Binnacle reads App Runner's logs, and ECS
  containers that use the `awslogs` driver, or FireLens sending to CloudWatch.
- The range may be too short: try `]`.

## See also

- [Logs](../screens/logs.md) for every key
- [Why did my deploy fail?](why-did-my-deploy-fail.md)
- [Is staging set up like production?](is-staging-like-production.md)
