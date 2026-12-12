# Security policy

## Reporting a vulnerability

Please **do not** open a public GitHub Issue for security vulnerabilities.

Report them privately using **[GitHub Security Advisories](https://github.com/marcatos/cuearr/security/advisories/new)** on **`marcatos/cuearr`**. Include steps to reproduce, impact, and any suggested fix if you have one.

We will acknowledge receipt and work with you on a coordinated disclosure timeline.

## Attaching diagnostics

For a bug report (or a private advisory that needs logs), attach a redacted bundle instead of raw files:

```sh
cuearr support-bundle --out /tmp/cuearr-bundle.tar.gz
docker exec cuearr cuearr support-bundle --out /data/cuearr-bundle.tar.gz
```

It is offline and read-only (the SQLite database is opened with `mode=ro`) and replaces every API key, token, password, password hash, OIDC/webhook/session secret, URL user-info and query value with `[REDACTED]`; job paths are reduced to file names. Open the JSON files and check them before you attach the archive. Never paste a real credential into an issue. See the [README](README.md#bug-report-bundle-cuearr-support-bundle).

## Supported versions

Security fixes target the latest release on the default branch unless otherwise noted in release notes.
