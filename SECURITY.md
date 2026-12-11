# Security policy

## Reporting a problem

Report privately through GitHub: the **Security** tab → **Report a vulnerability**. Please don't
post it in Discussions or anywhere public until it is fixed.

Include the output of `binnacle --version`, your OS, the steps to see the problem, and what an
attacker or a mistake could get from it.

**Don't send real account data.** Leave out account IDs, resource names, profile names, and any
secret. Show the problem with `binnacle --demo` or made-up names if you can.

If an AI tool found the problem, say so, and check it yourself before you report it. A made-up
report gets the reporter blocked.

## Supported versions

The latest release only. Update before you report.

## Scope

Of most interest:

- **Secret values.** Binnacle must never show, log, save, or send a secret's value. The Wiring
  check (`v`) reads values only after a yes, keeps short fingerprints in memory, and drops each
  value at once. Any path where a value leaks is high severity.
- **The read-only promise.** Any way Binnacle could create, change, or delete something in AWS.
- **Calls made without asking.** A billed call, or a secret read, that runs before the user says
  yes. (Listing S3 buckets in the background is the one stated exception; see
  `docs/permissions.md`.)
- **Credentials.** Anything that exposes AWS credentials or SSO tokens, or uses a profile the user
  did not pick.
- **The release chain.** The binaries and checksums on GitHub Releases.

Out of scope: problems that need someone to already run code or hold admin rights on your machine,
and what AWS itself allows a role to do.
