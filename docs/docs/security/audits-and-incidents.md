---
title: "Audits and incidents"
description: "Independent security audits of Hisar and security incidents, listed as they happen."
---

# Audits and incidents

Independent security reviews of Hisar and security incidents, listed here as they happen.

## Audits

Hisar has not had an independent security audit yet. What exists today:

- The complete source code of the apps, the server and the cryptography is public on [GitHub](https://github.com/tosunlab/hisar), with the [design reference](./threat-model.md) it is checked against.
- The cryptographic formats are frozen by test vectors (`core/crypt/vectors_test.go`) that every change must pass unchanged.
- Every pull request runs the Go, app and end-to-end tests; dependencies are checked with `govulncheck`, which fails CI on a reachable known vulnerability.
- Releases carry GitHub artifact attestations, so you can [verify](../contribute/ci-and-releases.md#verify-release-artifacts) that a download was built from the repository by its release workflow.

When an audit is done, its report and the fixes it led to will be listed here.

## Incidents

No security incidents have been reported. A confirmed incident affecting users will be listed here with what happened, who was affected, and what to do.

To report a problem, see [Report a vulnerability](./vulnerability-disclosure.md).

Next: [Build from source](../contribute/build-from-source.md).
