# Security policy

## Report a vulnerability privately

Report a vulnerability through GitHub's private reporting form: [Report a vulnerability](https://github.com/baori-ai/baori/security/advisories/new). Only the maintainers see the report.

Never put a vulnerability in a public issue, a pull request or a discussion. Others could use it before a fix is out.

Say what you found, how to reproduce it, the version of `baori` or the contract, and what an attacker could do with it. Leave out real keys and customer data.

## What happens next

1. We acknowledge your report within 72 hours.
2. We confirm the problem, or tell you why we think it is not one, and keep you informed while we work on it.
3. A fix ships as a new npm release, with a published GitHub security advisory that names you if you wish.

Please keep the problem private until the advisory is published.

## Supported versions

| Version                               | Gets fixes |
| ------------------------------------- | ---------- |
| The latest 0.x release of `baori`     | Yes        |
| The latest contract release candidate | Yes        |
| Earlier versions                      | No         |

Every Baori package is released at one version, so upgrade them all together.

## Scope

In scope:

- The npm packages built from this repository: `baori`, `create-baori` and the `@baori/*` packages.
- The guard and the deploy program.
- The contract: the schemas in `packages/contract`.

Out of scope:

- The fakes in the examples, which stand in for real services on purpose.
- Services of other vendors that a connector talks to. Report those to the vendor.
