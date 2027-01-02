---
title: "CI and service accounts"
description: "Give a CI pipeline read access to chosen vaults with a service account token, optionally approving each sign-in, and load the secrets in GitHub Actions with the Hisar action."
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

## GitHub Actions

The Hisar action installs `hisar` on the runner, reads the references you list with the service account token, and gives the values to the job's later steps as environment variables, masked in the log:

```yaml
jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@<commit SHA> # pin every action by its full commit SHA
      - uses: tosunlab/hisar/action@<commit SHA>
        with:
          token: ${{ secrets.HISAR_SERVICE_ACCOUNT_TOKEN }}
          secrets: |
            DEPLOY_TOKEN=hisar://Deploy/Fly.io/credential
            DATABASE_PASSWORD=hisar://Deploy/Postgres/password
          env-file: deploy.env # optional: a committed .env of references
      - run: ./deploy.sh # DEPLOY_TOKEN, DATABASE_PASSWORD and deploy.env's variables are set
```

Pin the action by a full commit SHA of this repository, not a branch: the commit also pins the `hisar` release the action installs and the checksums it checks it against. Take the SHA from a commit on `main` you have reviewed.

To keep the secrets out of the later steps, give the action a command instead. It runs with the secrets in its environment only, as `hisar run` does, with the values masked in its output, and nothing is exported:

```yaml
      - uses: tosunlab/hisar/action@<commit SHA>
        with:
          token: ${{ secrets.HISAR_SERVICE_ACCOUNT_TOKEN }}
          env-file: deploy.env
          run: ./deploy.sh
```

| Input | What it does |
|---|---|
| `token` | The service account token, from a GitHub secret. It names the Hisar server too. |
| `secrets` | One `NAME=hisar://vault/item/field` per line. Blank lines and lines starting with `#` are skipped. |
| `env-file` | A `.env` file whose `hisar://` references are read too, as `hisar run --env-file` reads them; one path per line for several. |
| `run` | A bash command to run with the secrets in its environment only. Without it, the secrets go to the job's later steps. |
| `version` | The `hisar` version to install. Empty installs the one the action pins. |
| `hisar-path` | A `hisar` already on the runner, used instead of downloading one. |

The action also puts `hisar` on the `PATH` for later steps, and its output `hisar-path` names it. With no `secrets`, `env-file` or `run`, it only installs `hisar`.

**How it works.**

- **Install:** it downloads the `hisar` archive for the runner (Linux, macOS or Windows, x64 or Arm64) from the `cli-X.Y.Z` release. The pinned version is checked against the checksums in the action's own `action/hisar-cli.sha256`, written when the release's artifact attestations were verified. Another `version` is checked against its [artifact attestation](../contribute/ci-and-releases.md#verify-release-artifacts) with the GitHub CLI, which must be on the runner, as on GitHub-hosted runners.
- **One sign-in:** every reference is read by one `hisar run`, so a service account that requires approval asks once per action step.
- **Masking:** each value is registered with `::add-mask::` before it is written anywhere, a multi-line value line by line, so it shows as `***` in the log. A plain `NAME=value` line in an env file is configuration in your repository and is exported without a mask.
- **Export:** the values are appended to `$GITHUB_ENV` with a random delimiter, so a value can hold any text, newlines included. As with `hisar run`, a variable the step already has (from the job's `env:`, say) keeps its value over an env file's, and an env file wins over a `secrets` line of the same name. Names the runner reserves, such as `GITHUB_*` and `RUNNER_*`, are refused.
- **Failure:** a reference that can't be read (an item that doesn't exist, a vault the service account wasn't given, a denied or expired approval) fails the step, and nothing is exported. An empty `token`, as in a workflow run for a pull request from a fork, fails it too.

**What to keep in mind.**

- The token reads every vault the service account was given until it expires. Keep it in a GitHub secret, give the service account only the vaults the pipeline needs, and prefer [Require approval](#require-approval) for tokens that deploy.
- Workflows run for pull requests from forks get no secrets, so the action fails there. Don't work around this with `pull_request_target`, which runs the fork's code with your secrets.
- Exported values are in the environment of every later step of the job, including the third-party actions it uses. Use `run` to keep them in one command, or a separate job.
- Masking hides the exact value. A value that is transformed (encoded, split, or printed a character at a time) is not masked, as with [`hisar run`](./secrets-in-commands.md#hisar-run). In `run`, `hisar` masks values of 4 bytes and more.
- With **Require approval**, each action step waits up to 3 minutes for your approval, then fails. Read everything a job needs in one action step.

## Other CI systems

Install the standalone `hisar` in the job, keep a `.env` of references in the repository, and run the step through `hisar run`:

```sh
version=X.Y.Z
curl -fsSLO "https://github.com/tosunlab/hisar/releases/download/cli-$version/hisar-$version-linux-amd64.tar.gz"
tar -xzf "hisar-$version-linux-amd64.tar.gz" hisar
HISAR_SERVICE_ACCOUNT_TOKEN=$HISAR_SERVICE_ACCOUNT_TOKEN ./hisar run --env-file deploy.env -- ./deploy.sh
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
