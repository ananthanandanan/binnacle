# Freshness

How old what you see is, when Binnacle reads AWS again, and what `r` does.

Binnacle shows what AWS said when it last asked. Most screens ask once, when they open, and again
when you press `r`. A few keep asking on their own. This page says which, so you know when to trust
a screen and when to press `r`.

## The short version

- **`r` reads the screen again from AWS**, on every screen that reads AWS.
- **Logs and Deploy watch update on their own**: logs every 3 seconds while following, a deploy
  every 5 seconds until it ends.
- **Everything else stays as read** until you press `r`, leave and come back, or switch profile.
- **Quick answers are kept for 10 seconds**, so moving back and forth does not ask AWS again.

## What updates on its own

| Screen | How often | Until |
| --- | --- | --- |
| [Logs](../screens/logs.md) | every 3 seconds, adding new lines at the bottom | you press `f` to pause, pick a fixed range, or leave |
| [Deploy watch](../screens/deploy-watch.md) | every 5 seconds | the deploy ends: it then says `not reading again` |

No other screen reads AWS in the background while you look at it.

## What stays as read

Home, the Service screen, Tasks, the lists (`:stacks`, `:databases`, `:secrets`), Who changed
what, Risks, the Settings diff, and every-environment are read when they open. After that, they
show the same answer until you press `r`.

Home's grid says when it was read, next to the products: `Products (4) · read at 20:09:28`.

A service that fails a minute after you opened Home still shows `ok` there until you press `r`.
During an incident, press `r` before you trust a screen, or open Deploy watch, which keeps
reading.

## The 10-second memory

Binnacle keeps three kinds of answer for 10 seconds:

- who you are logged in as (the profile's identity);
- Home's list of services;
- a service's details (its task definition and settings).

So going from Home to a service, back, and in again asks AWS once. After 10 seconds, the next
visit asks again.

`r` skips this memory and always asks AWS. An error is never kept: after you fix a login, the
next try asks again.

## The background reads

To fill Home's grid, Needs attention, and the Service screen's product column, Binnacle reads more
in the background: databases, stacks, stack exports, logins, files, and sites.

These run **once per profile and region**, and again on `r` on Home or the Service screen. They
are not read again when you move between screens, so a database made a minute ago shows only
after `r`.

## Things that are kept until you quit

| What | Kept until | Read again with |
| --- | --- | --- |
| Cost, on the Cost tab | you quit, per profile | `$` and `y` (another $0.01) |
| Your yes to listing secrets | you quit, per profile and region | nothing: it asks no more |
| Wiring check fingerprints | you leave the Settings diff | `v` and `y` |
| Links made on the Settings diff | you leave the Settings diff | `r` keeps them |

`r` on Risks and cost reads the risks again, for free. It never reads cost.

## Delays that come from AWS

Some data is late before Binnacle ever sees it:

- **Who changed what**: CloudTrail takes 5 to 15 minutes to add a new event. If a change you
  made a moment ago is missing, press `r` later.
- **Stopped tasks**: ECS keeps a stopped task for a short while, then forgets it, so an old crash
  may be gone from Tasks.
- **Cost**: Cost Explorer updates at least once a day, so today's spend may not be in it yet.

## When reading takes a while

A screen says it is reading while it asks AWS. Most reads stop after 15 seconds. Every-environment
and Logs `t` read every profile, and may take up to 60. A read that takes too long stops with an
error instead of hanging, and `r` tries again.

## See also

- [Home](../screens/home.md): what `r` reads there.
- [Deploy watch](../screens/deploy-watch.md): the screen that keeps reading.
- [Logs](../screens/logs.md): following, and fixed ranges.
- [Costs](costs.md): why cost is read only when you ask.
