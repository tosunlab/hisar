---
title: "Secrets in commands"
description: "Keep hisar:// references instead of secrets in .env files and templates, and let hisar run and hisar inject supply the values."
---

# Secrets in commands

Keep references instead of secret values in your `.env` files and configuration templates, and let `hisar` supply the values when a command runs.

## hisar run

`hisar run` starts a command with environment variables whose values are [secret references](./cli.md#secret-references), replaced by the real secrets:

```sh
GITHUB_TOKEN=hisar://Personal/GitHub/API%20token hisar run -- gh release list
```

- It resolves every reference in one request, so the app asks once and shows the command and the secrets it reads.
- The command gets the values in its environment. Hisar writes no resolved file.
- Output masking replaces the secret values it recognizes with `<concealed by hisar>`. Values shorter than 4 bytes, and output the command transformed (encoded, split, reversed), aren't masked. Masking needs pipes, so use `--no-masking` for commands that need the terminal itself: colors, prompts, full-screen tools.
- Signals are passed on, and `hisar run` exits with the command's exit code.

## .env files

Keep references, not values, in your `.env`:

```sh
# .env — safe to commit; it holds no secrets
DATABASE_URL=postgres://localhost:5432/app
DATABASE_PASSWORD=hisar://Work/Postgres%20staging/password
GITHUB_TOKEN=hisar://Personal/GitHub/API%20token
AWS_SECRET_ACCESS_KEY="hisar://Work/AWS prod/secret access key"
```

```sh
hisar run --env-file .env -- npm test
hisar run --env-file .env --env-file .env.local -- docker compose up
```

Several `--env-file` options apply in order. Variables already in your environment win, unless they are references themselves.

In GitHub Actions, the [Hisar action](./ci-and-service-accounts.md#github-actions) reads the same file for a job, with a service account token.

### Move a .env file into Hisar

`hisar import` stores the secret values of an existing `.env` in an item and rewrites the file with references:

```sh
hisar import .env --dry-run                           # what it would store and how the file would change
hisar import .env -v Work --item "shop"               # stores them in Work › shop
hisar import .env --keys STRIPE_KEY,DATABASE_PASSWORD # choose the variables; by default the ones that look secret
```

Values that don't look secret, such as `PORT`, are kept as they are. Then run your command with `hisar run --env-file .env -- <command>`.

## hisar read

`hisar read` prints one value, for scripts that need it on standard output:

```sh
hisar read hisar://Personal/GitHub/otp
curl -H "Authorization: Bearer $(hisar read hisar://Work/API/token)" https://api.example.com
```

Prefer `hisar run` where you can: a value in a shell variable or a command line can end up in your shell history or process list.

## hisar inject

When a program reads secrets from a configuration file instead of its environment, keep a template and let `hisar inject` write the real file:

```yaml
# config.tmpl — safe to commit
database:
  host: db.internal
  password: {{ hisar://Work/Postgres%20staging/password }}
replicas: {{ .Values.replicas }}   # not a reference, so it stays as it is
```

```sh
hisar inject -i config.tmpl -o config.yml            # a new file readable only by you (0600)
hisar inject -i config.tmpl -o config.yml --force    # replace an existing file
hisar inject -i config.tmpl --stdout | kubectl apply -f -
```

- A reference is `{{ hisar://<vault>/<item>/<field> }}`, on one line. Any other `{{ … }}` stays as it is, so Helm, Go and Jinja templates keep their own expressions.
- `hisar inject` checks the whole template before it asks for a secret, then asks once for every reference. If one can't be found, it names the line and writes nothing.
- The result is written to a temporary file and renamed, so `-o` never holds a partial result. It never replaces a file without `--force` and never follows a symlink.

The output file holds the secrets in plain text: keep it out of version control and delete it when you are done. Where a program can read its environment, `hisar run` is better.

## What an approval covers

Approving a terminal lets every `hisar` command in it read any vault, until 10 minutes after its last command or until Hisar locks. A command you run with secrets has the real values and can write them to a file, send them elsewhere or print them encoded, which masking doesn't catch. Approve only commands you would run yourself, and let [coding agents](./coding-agents.md) use `hisar mcp`, which is narrower.

Next: [CI and service accounts](./ci-and-service-accounts.md).
