<!-- Made by go run ./internal/docgen from the help in internal/ui/help.go and docs.go. Do not edit by hand. -->

# All keys

Every key on every screen, as the help (`?`) shows it. On any screen, `?` lists that
screen's keys, and `m` there explains every mark (see the [glossary](glossary.md)).

## Everywhere

| Key | Does |
| --- | --- |
| `?` | show or hide this screen's keys |
| `:` | the palette: jump to a service, list, profile, or region |
| `esc` | back, or clear what you typed first |
| `q` | quit (`ctrl+c` always quits) |

While you type a filter or in the palette, keys are text: `?`, `:`, and `q` type themselves.

## Profile picker

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move |
| `/` | filter: show only profiles with this text |
| `enter` | pick this profile |
| `?` | more keys of the list |
| `q` | quit |

## Home

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move (g G: first, last) |
| `←` `→` `h` `l` `e` | on the grid: the environment before, after (e: the next one) |
| `tab` | switch between the products grid and the service list |
| `/` | filter: show only services with this text |
| `enter` | open the service |
| `r` | read the account, services, databases, and stacks again from AWS |
| `esc` | clear the filter, or pick another profile |
| `?` | show or hide this help |
| `q` | quit |

Answers from AWS are kept for 10s, so going back and forth is quick. r always asks AWS again.

## Service

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | scroll (g G: top, bottom) |
| `v` | check secret keys: is every key it asks for there? (asks first) |
| `e` | see this app in every environment, one column each |
| `w` | watch its deploy: new tasks, health checks, old ones stopping (ECS) |
| `t` | see its tasks: running, starting, and why recent ones stopped (ECS) |
| `h` | who changed this service: its CloudTrail write actions |
| `[` `]` `enter` | move in the product's column (on the left); enter: its list |
| `l` | read this service's logs |
| `d` | compare its settings with another service |
| `c` | copy the commands under "Command behind this" |
| `r` | read the service again from AWS |
| `esc` | back to where you opened it: Home, a list, Risks, or another service |
| `?` | show or hide this help |
| `q` | quit |

Answers are kept for 10s; r asks AWS again. v reads secrets only after you say y, and keeps only key names and fingerprints.

## Logs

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

Log lines stay in memory and on screen only. They are never written to a file.

## Tasks

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move between tasks |
| `g` `G` | first, last task |
| `l` | read this task's logs (a stopped task: a minute before it started to a minute after it stopped) |
| `r` | read the tasks again from AWS |
| `esc` | back to the Service screen |
| `?` | show or hide this help |
| `q` | quit |

Running tasks come first, then tasks that stopped in about the last hour (ECS forgets them after that), newest first. A stopped task shows why it stopped and each container's exit code.

## Deploy watch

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

Reads the deploy again every 5s until it finishes or fails. Every call it makes is free. Health checks come from the load balancer (elasticloadbalancing:DescribeTargetHealth); without one, ECS checks the containers only.

## Settings diff: pick a service

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move |
| `tab` | show the services of the next profile |
| `/` | filter: show only services with this text |
| `enter` | compare with this service |
| `esc` | clear the filter, or go back |
| `?` | show or hide this help |
| `q` | quit |

Compare with a service in any profile, for example staging with production.

## Settings diff

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move between settings |
| `g` `G` | first, last setting |
| `v` | check values: read the secrets and compare them (asks first) |
| `m` | link this setting with one of another name; m again unlinks |
| `h` | hide or show settings that are the same |
| `p` | pick another service to compare with |
| `c` | copy the commands that read both services |
| `r` | read the right side again from AWS |
| `esc` | back to the Service screen |
| `?` | show or hide this help |
| `q` | quit |

Secrets are read only when you press v and then y. Each secret is read once, turned into fingerprints with a key that changes every run, and dropped at once: values are never shown or saved. Before that, "other secret" means two different secrets, which may still hold the same value. Plain text that looks secret shows only a fingerprint.

## Every environment

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move between settings |
| `←` `→` | show other columns, when they do not all fit |
| `v` | check values: read the secrets and compare them (asks first) |
| `h` | hide or show settings that are the same everywhere |
| `r` | read every profile again from AWS |
| `esc` | back to the Service screen |
| `?` | show or hide this help |
| `q` | quit |

One column per service of this app, in every profile: the same name, or the same name without words like dev, staging, or prod. Equal values share a letter (A, B, …); a letter that differs from most is colored. Secrets show as "secret" until v reads them, after you say y.

## Stacks, databases, and secrets

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move |
| `g` `G` | first, last row |
| `/` | filter: show only rows with this text |
| `enter` | open the service that uses it (databases, secrets) |
| `c` | copy the AWS CLI commands that read this list |
| `r` | read the list again from AWS |
| `esc` | clear the filter, or go back to where you opened the list |
| `?` | show or hide this help |
| `q` | quit |

Open with : then stacks, databases, or secrets. Secret names only: no value is read. "Used by" means a service on Home names it: a secret in its settings; a database by its address, its RDS secret, the same stack, a stack export, or the stack that made its secret. No value is read. Listing secrets calls secretsmanager:ListSecrets, which AWS bills at about $0.05 per 10,000 calls, so it asks first, once for each profile and region; the other calls are free.

## Who changed what

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move; ↓ on the last row reads the next page |
| `g` `G` | first, last row read |
| `n` | read the next page |
| `/` | filter: show only changes with this text (in the pages read) |
| `enter` | see the change in full (request field names only, no values) |
| `c` | copy the AWS CLI command that reads this list |
| `r` | read the newest changes again from AWS |
| `esc` | clear the filter, or go back |
| `?` | show or hide this help |
| `q` | quit |

Write actions from CloudTrail's event history (cloudtrail:LookupEvents, free), newest first, 50 a page. New events take 5 to 15 minutes to show · this region and global (IAM) events only · the last 90 days. In production the actions are red. ⚑ marks a secret that more than one service on Home uses. A request can hold settings and secrets, so only its field names show; the copied command prints the whole event.

## Risks and cost

| Key | Does |
| --- | --- |
| `tab` `shift+tab` | switch between risks and cost |
| `↑` `↓` `k` `j` | move between risks, or scroll the cost |
| `enter` | open the service a risk is about, or its list; on Cost, read cost |
| `$` | read cost: one ce:GetCostAndUsage call, billed $0.01 (asks first) |
| `y` `n` | while it asks: read cost, or don't |
| `c` | copy the AWS CLI commands behind this tab |
| `r` | look for risks again |
| `esc` | back to where you opened it |
| `?` | show or hide this help |
| `q` | quit |

Risks come from calls that are free: rds:DescribeDBInstances and DescribeDBClusters, cloudformation:DescribeStacks, ecr:DescribeImageScanFindings, and the services on Home. Cost comes from Cost Explorer, which bills $0.01 a call, so it is read only after you press $ and say y, and kept until you quit. It is never written anywhere. The copied aws ce command is billed too.

## How services are sorted

| Key | Does |
| --- | --- |
| `↑` `↓` `k` `j` | move |
| `enter` | open the service |
| `esc` | back to where you opened it |
| `?` | show or hide this help |
| `q` | quit |

Each service goes in a product and an environment: from .binnacle.yaml first, then AWS tags (Environment, Application, Component), then the words of its name, its ECS cluster's, then the profile's. A plain name may be guessed production when its product is in staging. If any of them says production, it is production. The badges at the top come from this.

## Palette (:)

| Key | Does |
| --- | --- |
| `text` | find a service, a list, profile NAME, or region NAME |
| `↑` `↓` | move |
| `tab` | fill in the picked line |
| `enter` | go |
| `esc` | close |

Open it with : on any screen but the picker, when no filter is being typed.

## Help (?)

| Key | Does |
| --- | --- |
| `m` | what the marks mean; m again: back to the keys |
| `esc` `?` `q` | close the help |
| `:` | close the help and open the palette |
