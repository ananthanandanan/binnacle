# Palette and help

Two things that work on every screen: `:` jumps anywhere, and `?` says what the keys do and what
the marks mean.

## Get here and back

- `:` opens the palette over the screen you are on. `enter` goes where you picked; `esc` closes
  it and leaves you where you were.
- `?` opens the help for the screen you are on. `?`, `esc`, or `q` closes it. While it shows, `m`
  switches to the marks legend and back.
- Neither works on the profile picker, which has its own `?` (`/` filters it instead). Neither
  works while you type a filter: there, `:` and `?` are text.

## What it looks like

The palette, opened on Home with nothing typed yet:

```text
  : ▌
  › home                              the service list
    stacks                            CloudFormation stacks and their status
    databases                         RDS databases and who uses them
    secrets                           secret names and who uses them; never values
    changes                           who changed what: CloudTrail's write actions
    risks                             what to fix: open databases, failed stacks, scans
    cost                              cost by AWS service; $0.01 a read, asks first
    groups                            how services are sorted into products and environments
    service helpdesk-api-production   ECS · acme-main
    service helpdesk-api-staging      ECS · acme-main
    ...
    profile acme-dev                  SSO · eu-west-1
    profile acme-staging              SSO · eu-west-1
    1 of 50
  enter go · ↑↓ move · tab fill in · esc close
```

After typing `stor`:

```text
  : stor▌
  › service storefront-prod-api      ECS · acme-main
    service storefront-staging-api   ECS · acme-main
    service storefront-prod-web      App Runner
    service storefront-staging-web   App Runner
  enter go · ↑↓ move · tab fill in · esc close
```

The help on Home, and its marks legend after `m`:

```text
  Keys on Home
  ↑ ↓  k j      move (g G: first, last)
  ← →  h l  e   on the grid: the environment before, after (e: the next one)
  tab           switch between the products grid and the service list
  /             filter: show only services with this text
  enter         open the service
  r             read the account, services, databases, and stacks again from AWS
  esc           clear the filter, or pick another profile
  ?             show or hide this help
  q             quit
  Answers from AWS are kept for 10s, so going back and forth is quick. r always asks AWS again.
  m what the marks mean · esc or ? close · : jump to a service, profile or region
  docs https://ananthanandanan.github.io/binnacle/screens/home/
```

```text
  What the marks mean
  ●          running, healthy, or done
  ◐          in progress: a deploy, a rollout step, a health check
  ▲          needs a look: degraded, a risk, a warning
  ✘          failed, or missing
  ○          paused, or not started yet
  ✔          checked, and fine
  –          none, or nothing to show
  ⚑          a secret more than one service reads
  db?        a database address in a secret that nothing links
  +2         two more of this kind, not named to save room
  NO ENV  ?  no environment: nothing says where it runs
  ◀ ▶ ≠ !    diff: left only, right only, different, same secret
  red production, failed, or a high risk · amber take care · green fine
  m or esc back to the keys · ? close this help
```

## Keys

The palette:

<!-- keys: Palette (:) -->

| Key | Does |
| --- | --- |
| `text` | find a service, a list, profile NAME, or region NAME |
| `↑` `↓` | move |
| `tab` | fill in the picked line |
| `enter` | go |
| `esc` | close |

<!-- end of keys -->

`ctrl+p` and `ctrl+n` also move up and down, since `k` and `j` are text here.

The help:

<!-- keys: Help (?) -->

| Key | Does |
| --- | --- |
| `m` | what the marks mean; m again: back to the keys |
| `esc` `?` `q` | close the help |
| `:` | close the help and open the palette |

<!-- end of keys -->

## What you see

### The palette

Type a few letters, and the list keeps only what matches. Every word you type must be in the line;
lines that start with your words come first. It offers:

| Line | Does |
| --- | --- |
| `home` | back to Home |
| `stacks`, `databases`, `secrets` | open that [list](lists.md). `secrets` asks first: listing them is billed. |
| `changes` | [Who changed what](who-changed-what.md) in the whole account |
| `risks`, `cost` | [Risks and cost](risks-and-cost.md), on that tab. Reading cost is billed and asks first. |
| `groups` | [How services are sorted](groups.md) |
| `service NAME` | open a service on Home: this profile and region only |
| `profile NAME` | switch to another profile, as if you picked it in the picker. `current` marks the one you are on. |
| `region NAME` | look at the same profile in another region |
| `quit` | quit |

The grey text after each line says what it is: a service's kind and cluster, a profile's login and
region. When more lines match than fit, `1 of 50` says where you are. When nothing matches, it
says so and suggests what to type.

**Regions.** The palette lists AWS's public regions. To reach one not on the list, type it in
full, like `region ap-east-2`: it is offered as `typed in`. A region picked this way is for this
profile only: switching profile goes back to each profile's own region. Picking the profile's own
region again goes back to normal.

### The help

`Keys on ...` names the screen, then each key and what it does, in the screen's own order. Under
the keys, a few words on how the screen works, like how long answers are kept or which calls are
billed. Then a line with `m` for the marks, how to close, and `:`, and last, the address of the
screen's page on this site, when the window has room for it.

`m` shows **What the marks mean**: every mark Binnacle draws, one meaning each, and what the
colours mean. The [glossary](../reference/glossary.md) has the same marks, with where each one shows
and what to do about it. Every key on every screen is also on [All keys](../reference/keys.md).

## AWS calls

The palette and help read nothing themselves. What you pick does:

| Pick | Calls |
| --- | --- |
| `profile NAME`, `region NAME` | what Home reads: `sts:GetCallerIdentity`, then the services, then the background reads |
| a list, `changes`, `risks`, `cost` | that screen's calls; `secrets` and `cost` ask first |
| `service NAME` | the Service screen's calls |

See [Permissions and costs](../permissions.md).

## Good to know

!!! note "Keys in the help"

    While the help shows, the screen's keys do nothing, so a key pressed to close it does not also
    act on the screen. `q` closes the help instead of quitting. `:` closes it and opens the
    palette.

!!! tip "`tab` fills in"

    `tab` copies the highlighted line into what you type, so you can add to it: `tab` on `region
    eu-west-1` then change the end, or `tab` on `profile acme-dev` to check it before `enter`.

## Questions

### Can I open a service from another profile?

Not in one step. `service` lines are the services on Home, in this profile and region. Switch with
`profile NAME` first, then `:` again. To compare across profiles, use `d` or `e` on the Service
screen.

### How do I go back to my profile's own region?

`:` then `region` and the profile's region (marked `current` when it is the one you are on), or
switch profile. Either way, the profile's own region comes back.

### Why is the picker's help different?

The picker is a plain list with its own keys and its own `?`. Every other screen shares this help,
the palette, and the marks legend.

### Where is the full list of keys?

On [All keys](../reference/keys.md), made from the same tables the help shows, so the two always
agree.
