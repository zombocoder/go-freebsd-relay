# Security Policy

## Supported versions

Security fixes are made on the `main` branch and released as a new version
of the latest release (currently 0.x).

## Reporting a vulnerability

Please **do not open a public issue** for security problems. Report them
privately through GitHub:
[Report a vulnerability](https://github.com/zombocoder/go-freebsd-relay/security/advisories/new).

Please include what you can of the following:

- the affected function and the commit you tested;
- the FreeBSD version (`freebsd-version -ku`), the architecture and the
  relayd package version (`pkg info relayd`);
- a minimal program or the steps that reproduce the problem;
- the expected impact, for example memory corruption in the C shim, a
  crash or desynchronization of relayd, or the wrong host or table being
  changed.

You should get a first response within a week. When a fix is available,
the advisory is published with credit to the reporter unless you prefer
otherwise.

## Scope

The library, its C shim, and its handling of relayd's control protocol.
Vulnerabilities in relayd itself belong upstream, to
[KlaraSystems/freebsd-relayd](https://github.com/KlaraSystems/freebsd-relayd)
and OpenBSD. See [docs/security.md](docs/security.md) for the threat model.
