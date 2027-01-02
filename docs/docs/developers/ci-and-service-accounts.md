---
title: "CI and service accounts"
description: "Give a CI pipeline read access to chosen vaults with a service account token, optionally approving each sign-in."
---

# CI and service accounts

Let a CI pipeline read the secrets it needs without a person signing in, with a token that reads only the vaults you give it.

A **service account** is an account for machines. It belongs to you, reads only the shared vaults you give it, and can't change anything. Its **token** is shown once, when you create it, and expires.

## Create one

1. Put the secrets the job needs in a shared vault, such as "Deploy". The Personal vault can't be given to a service account.
2. Create the service account:
   - **Mac:** **Settings → Developer tools → Service accounts → Create service account…**
   - **iPhone:** **Settings → Service accounts → Create service account**
   - **Command line:** `hisar service-account create "GitHub deploy" -v Deploy --expires-in 90`
3. Give it the vaults it needs, and choose how long the token lasts: 90 days by default, at most a year.
4. Copy the **Token**. "Anyone with this token can read these vaults until it expires. Hisar shows it only now."
5. Store it as the CI secret `HISAR_SERVICE_ACCOUNT_TOKEN`.

## Use it in a pipeline

Install the standalone `hisar` in the job, keep a `.env` of references in the repository, and run the step through `hisar run`. A GitHub Actions example:

```yaml
- name: Install hisar
  run: |
    version=0.2.1
    curl -fsSLO "https://github.com/tosunlab/hisar/releases/download/cli-$version/hisar-$version-linux-amd64.tar.gz"
    tar -xzf "hisar-$version-linux-amd64.tar.gz" hisar
    sudo install hisar /usr/local/bin/
- name: Deploy
  env:
    HISAR_SERVICE_ACCOUNT_TOKEN: ${{ secrets.HISAR_SERVICE_ACCOUNT_TOKEN }}
  run: hisar run --env-file deploy.env -- ./deploy.sh
```

Check the archive against the release's `SHA256SUMS` in your pipeline, as [Install the apps](/get-started/install/?platform=cli) shows.

With the token set, `hisar` signs in as the service account. It reads only the vaults the account was given, and only `whoami`, `vaults`, `ls`, `get`, `read`, `run` and `generate` work: every command that would change something refuses. `hisar run` doesn't pass the token on to the command it runs.

## Require approval

For a token you want to stay useless on its own, turn on **Require approval** when you create the service account, or later with `hisar service-account require-approval "GitHub deploy"`.

- Each sign-in then waits up to 3 minutes until you approve it on your iPhone (**Approvals**) or on your Mac (**Settings → Developer tools → Service accounts**).
- The request shows the IP address the server saw and what the runner reports about itself, such as the CI provider, repository and run, marked "Reported by the runner".
- Until you approve, the server gives the token holder nothing, so a leaked token alone reads nothing.
- One approval covers one `hisar` command for up to an hour: read everything a job needs with one `hisar run --env-file`.
- Approval can't be turned off later; create a new service account instead.

## Manage

```sh
hisar service-account list
hisar service-account grant "GitHub deploy" Staging
hisar service-account revoke "GitHub deploy" Staging    # takes the vault back and gives it a new key
hisar service-account delete "GitHub deploy"
```

Taking a vault back, or deleting the service account, makes your app encrypt the vault again with a new key. Anything a job already read stays with whoever has it: change secrets a leaked token could read.

How service accounts sign in and which keys they hold: [Service accounts](../security/service-accounts.md).

Next: [Coding agents](./coding-agents.md).
