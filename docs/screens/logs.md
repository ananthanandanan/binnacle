# Logs

A service's CloudWatch log lines, newest at the bottom, following new ones as they come. Pick a
line to see it in full, every line of its request, or the same moment in another environment.

## Get here and back

- `l` on the Service screen: the service's lines from the last 15 minutes, following.
- `l` on Tasks: one task's lines. For a stopped task, from a minute before it started to a minute
  after it stopped; for a running one, the last hour.
- `l` on Deploy watch: the service's lines, as from the Service screen.

`esc` first clears the request, then the filter. Then it goes back to the logs you pressed `t` on,
if you did, or else to where you opened the logs: the Service screen, Tasks, or Deploy watch.

## What it looks like

```text
 binnacle DEMO (made-up data) · profile acme-dev · account 123456789012 · region eu-west-1      DEV

  storefront-api › logs · following · last 15m · 424 lines
    20:11:00  INFO   request_id=r-5b18d8cb GET /api/products started
    20:11:00  INFO   request_id=r-5b18d8cb GET /api/products 200 27ms
    20:11:04  INFO   request_id=r-5f18df17 POST /api/tickets started
    20:11:04  INFO   request_id=r-5f18df17 POST /api/tickets 200 23ms
    20:11:08  INFO   GET /health 200 1ms
    20:11:12  INFO   GET /health 200 1ms
    20:11:16  INFO   request_id=r-4f168750 GET /api/orders/{id} started
    20:11:16  INFO   request_id=r-4f168750 GET /api/orders/{id} 200 24ms
    20:11:20  INFO   request_id=r-d731a0e5 GET /api/invoices started
    20:11:20  WARN   request_id=r-d731a0e5 database query took 1840ms (slow)
  ▸ 20:11:20  INFO   request_id=r-d731a0e5 GET /api/invoices 200 1903ms
  ── request r-d731a0e5 · r: all lines for this request ──────────────────────────────────────────
  20:11:20.323 · container app · task 4b8d0e7f1a2c
  INFO request_id=r-d731a0e5 GET /api/invoices 200 1903ms

  $ aws logs tail /ecs/storefront-api --follow --since 15m --log-stream-name-prefix ecs/app/
    --profile acme-dev

  ↑↓ move · / filter · f follow on/off · r same request · [ ] range
  t same time, other env · y copy line · c copy command · esc back · ? help
```

## Keys

<!-- keys: Logs -->

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move between lines |
| `pgup` `pgdn` | move 10 lines |
| `g` `G` | oldest, newest line |
| `/` | filter: show only lines with this text |
| `f` | following on or off (reads new lines every 3s) |
| `r` | show every line of the request on the picked line |
| `[` `]` | shorter or longer time range (15m, 1h, 24h) |
| `t` | same time in another environment of this app (asks which, when there are several) |
| `y` | copy the picked line |
| `c` | copy the aws logs tail command |
| `esc` | clear the request, then the filter, then go back |
| `?` | show or hide this help |
| `q` | quit |

<!-- end of keys -->

## What you see

### The title line

`storefront-api › logs · following · last 15m · 424 lines`:

- **`following`** (green): new lines are read every 3 seconds and added at the bottom. **`paused`**
  (amber): `f` stopped that. Logs of a fixed time range, like a stopped task's, show neither.
- **`last 15m`**: the time range. `[` and `]` step through 15 minutes, 1 hour, and 24 hours, and
  read again. A fixed range shows as times, like `20:05–20:08`.
- **`424 lines`**: how many were read. `newest 2,000 lines` means the range held more: the first
  read keeps the newest 2,000, and the screen keeps at most 5,000 in all, dropping the oldest.
- With a filter: `filter: slow (15 of 424)`. With a request: `request r-d731a0e5 (3 of 424)`.

### The lines

Each line: the time, the level, and the message. The level is found near the start of the line, in plain text (`ERROR ...`) or JSON (`"level":"error"`): `ERROR` red, `WARN` amber, `INFO`
blue, `DEBUG` grey, or blank when the line says none. `▸` marks the picked line. Move it and the
list stops sliding: the picked line stays where it is while new lines come in. `G` goes back to
the newest.

### The picked line

Under the list:

- **The rule:** when the line names a request, it says so: `── request r-d731a0e5 · r: all lines
  for this request`. A request is a value named like `request_id=`, `requestId`, `trace_id`, or
  `correlation-id`, or else the first UUID on the line.
- **Where it came from:** the exact time, the container, and the task.
- **The message**, in full, over up to two lines.
- **The command** that reads the same logs with the AWS CLI. `c` copies it.

### Same time in another environment (`t`)

`t` looks for the same app in every profile (the same way `e` on the Service screen does), then
opens its logs around the picked line's time: from 10 minutes before to 10 minutes after. With
more than one other environment, it asks which:

```text
  Same time (20:11:20) in which environment?
  › 1  acme-staging  profile acme-staging · storefront-api
    2  acme-prod  profile acme-prod · storefront-api
    3  staging  profile acme-main · storefront-staging-api
    4  prod  profile acme-main · storefront-prod-api

  ↑↓ or 1-9 pick · enter open its logs · esc cancel
```

The logs it opens say where they are from, in the title and in the top bar:

```text
 binnacle DEMO · logs from profile acme-main · region eu-west-1 · Home is on acme-dev    PRODUCTION

  storefront-prod-api › logs · prod at 20:11:20 · 20:01–20:11 · 287 lines
```

`t` again offers the other environments, leaving out the one you started from and the one on
screen. `esc` goes back to the logs you started from, as they were.

## AWS calls

| Call | When | Cost | Asks first |
| --- | --- | --- | --- |
| `logs:FilterLogEvents` | on open, on `[` `]`, then every 3 seconds while following | no per-call price listed by AWS | no |
| the Home service-list calls, for every profile, then the Service screen calls for each match | the first `t` on these logs | free | no |

`t` reads every profile in your AWS config, so those profiles need the same permissions. See
[Permissions and costs](../permissions.md).

## Good to know

!!! note "Nothing is written to disk"

    Log lines stay in memory and on screen only. `y` copies one line to the clipboard, through
    your terminal; some terminals block this, and then you can select the text instead.

!!! tip "A stopped task's logs"

    On Tasks, pick a task that stopped and press `l`: you get exactly its lines, from a minute
    before it started to a minute after it stopped. That works when the service's log streams are
    named by task, as the `awslogs` driver does.

## Questions

### Why is there no `f` or `[ ]` on these logs?

They are a fixed time range: a stopped task's, or another environment's opened with `t`. Those
cannot follow or change range, so the keys line leaves `f` and `[ ]` out. Go back with `esc` to
the service's own logs.

### Why does `r` say "This line names no request"?

The line has no request ID Binnacle can find: no `request_id=`, `requestId`, `trace_id`, or
`correlation-id`, and no UUID. Lines like health checks often have none.

### Why does `t` say no other environment has this app?

It found the app in no other profile, or only where you are. It looks for the same product and
part, sorted the way Home sorts them, so `storefront-staging-api` and `storefront-prod-api` are the
same app. `:groups` shows how each service was sorted.

### Can the logs miss a line?

New lines can take a few seconds to reach CloudWatch, so each read looks 30 seconds back and skips
lines already shown. A range with more than 2,000 lines shows only the newest; narrow the range
with `[`, or filter.

### Why does the top bar change on `t`?

The lines come from another profile, so the top bar says which one, and that Home is still on
yours. Nothing else switches: `esc` brings back your own logs and top bar.
