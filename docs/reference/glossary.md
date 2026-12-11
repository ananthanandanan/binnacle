# Glossary

Every mark, colour, and word Binnacle shows, what it means, and what to do about it. In the app,
`?` then `m` shows the same marks.

## Marks

One mark has one meaning, on every screen.

<!-- marks: made by go run ./internal/docgen from internal/ui/marks.go; do not edit by hand -->

| Mark | Colour | Means | Shows on | What to do |
| --- | --- | --- | --- | --- |
| `●` | green | Running, healthy, or done | A service, deploy, or stack that is fine; a database that is available | Nothing. |
| `◐` | amber | In progress: a deploy, a rollout step, a health check | A service deploying; a database starting or changing; a stack being updated; a Deploy watch step | Wait, or press `w` on the service to watch the deploy. |
| `▲` | amber | Needs a look: degraded, a risk, a warning | A service running fewer tasks than it wants; a stack whose update rolled back; a risk in Needs attention (red for a high risk) | Open it. `t` on a service shows why tasks stopped; `:risks` says how to fix a risk. |
| `✘` | red | Failed, or missing | A failed deploy or Deploy watch step; a stack that failed, or whose creation rolled back; a failed call on Who changed what; a key missing from a secret in the Wiring check | Open it: the Service screen gives AWS's reason; `t` and `l` show the tasks and logs. |
| `○` | grey | Paused, or not started yet | An App Runner service paused or an ECS service scaled to 0; a stopped database; a Deploy watch step not reached yet | Nothing, unless it should be running. |
| `✔` | green | Checked, and fine | The Wiring check finding every key; a Deploy watch step done; Risks finding nothing to fix | Nothing. |
| `–` | grey | None, or nothing to show | A grid cell where a product has nothing in that environment; a setting on one side only; TASKS for App Runner | Nothing: it is there so an empty space is never mistaken for a missing read. |
| `⚑` | amber | A secret more than one service reads | Who changed what, next to a changed secret | A change to it reaches every service that reads it. `:secrets` shows which ones. |
| `db?` | plain | A database address in a secret that nothing links | The Home grid and the product column | It is not an error. A service reads a database address from a secret, but Binnacle could not prove which database. Open the row: it names the secret, and any database named like the product. |
| `+2` | grey | Two more of this kind, not named to save room | Grid cells, counting logins, files, and sites when the window is narrow; the top bar, past four environment badges | Widen the window, or open the product's service to see them all. |
| `NO ENV` `?` | plain | No environment: nothing says where it runs | The grid's NO ENV column; a grey `?` badge in the top bar | `:groups` shows why. Tag it, rename it, or add a rule to the config file. |
| `◀` `▶` `≠` `!` | plain | Diff: left only, right only, different, same secret | The Settings diff's RESULT column | See [Settings diff results](#settings-diff-results) below. |

<!-- end of marks -->

## Colours

| Colour | Means |
| --- | --- |
| red | production, something that failed, or a high risk |
| amber | take care: in progress, needs a look, or staging |
| green | fine, or dev |
| blue | the cursor and keys; an environment named only in your config file |
| grey | no data, not started, or not known |

Production is always red: its badge, its column on the grid, its changes on Who changed what
(when a profile also holds other environments), and its risks. Showing something red by mistake
is the safe mistake; showing production as anything else is the one Binnacle must not make.

## Environment badges

The top bar ends with a badge for each environment on the screen.

| Badge | Means |
| --- | --- |
| `PRODUCTION` red | production, from a tag, a word in the name, the cluster, the profile, or your config |
| `STAGING` amber | staging, or a word like `uat` or `preprod` |
| `DEV` green | dev, or a word like `test`, `qa`, or `sandbox` |
| a name of yours, blue | an environment from your [config file](../config.md) that is not production |
| a tag's value, grey | an `Environment` tag value Binnacle does not know, like `PERF` |
| `?` grey | some services here say no environment (see `NO ENV`) |

On Home and the lists, you see every environment the profile holds. On a service's own screens
(Service, Logs, Tasks, Deploy watch), you see only that service's environment, or none when it has
none. A narrow window cuts each badge to four letters (`PROD`, `STAG`). After four badges, `+N`
counts the rest.

## Where you are

| Mark | Means |
| --- | --- |
| `›` | the row the cursor is on |
| `▸` | the environment picked on the grid; the picked log line; the open tab on Risks |
| `│` | the picked profile in the picker; the line between the product column and the screen |
| `▌` `▏` | where you are typing |
| `…` | text cut to fit; widen the window to see it all |

## Service states

Home and the product column show each service's state as a mark and a word.

| Word | Mark | Means |
| --- | --- | --- |
| `ok` | `●` | running as many tasks as it wants, with no deploy under way |
| `deploying` | `◐` | a deploy is under way |
| `degraded` | `▲` | running fewer tasks than it wants |
| `failed` | `✘` | its last deploy, or its creation, failed |
| `paused` | `○` | an App Runner service paused, or an ECS service set to 0 tasks |

## Settings and secrets

Binnacle never shows a secret's value. These are what it shows instead.

| Shown | Means |
| --- | --- |
| `secret ledger/staging` | the value comes from this Secrets Manager secret or Parameter Store parameter. Its value is not read. |
| `hidden · fp 271b` | a plain setting that looks secret, by its name or its text (an API key, a private key). Only a short fingerprint shows. |
| `postgres://app:•••@…` | an address with a password in it; the password is replaced by `•••` |
| `fingerprint`, `fp` | a short code made from a value with a key that changes every time Binnacle starts. Equal fingerprints mean equal values, on this screen, in this run. It cannot be turned back into the value. |

### Settings diff results

The RESULT column of the [Settings diff](keys.md#settings-diff).

| Result | Means |
| --- | --- |
| `= same` | the same plain value on both sides |
| `= same value` | two secrets, read with `v`, that hold the same value |
| `≠ different` | plain values that differ |
| `≠ other secret` | each side reads a different secret. Not read yet, so the values may still match: press `v`. |
| `≠ value differs` | two secrets, read with `v`, that hold different values |
| `↔ other name` | this value is on the other side under another name, like a shared secret |
| `◀ left only` / `▶ right only` | only one side has this setting |
| `! same secret` | both sides read the very same secret: staging reading production's key, say |
| `! same value` | a setting that looks secret has the same value on both sides |
| `! secret / plain` | a secret on one side, plain text on the other |
| `✘ key missing` | the setting names a key its secret does not have. The service will likely fail to start. |
| `✘ should match` | you linked these two with `m`, but their values differ |
| `? cannot read` | `v` could not read this secret; the details below say why |

## Times and counts

| Shown | Means |
| --- | --- |
| `40s` `3m` `5h` `14d` | how long ago. Hours run up to 48 (`26h`), then days. |
| `5h ago` | the same, in lists with room for it |
| `1/2` | tasks running, of tasks wanted |
| `read at 15:38:39` | when Binnacle last asked AWS; `r` asks again |
