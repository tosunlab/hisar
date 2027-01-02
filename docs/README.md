# Hisar docs

The documentation site at [docs.tryhisar.com](https://docs.tryhisar.com), built with [Docusaurus](https://docusaurus.io/docs). Pages are Markdown files in `docs/`, in the order of the hand-written `sidebars.ts`. Every document of the repository lives here: the user guides (`get-started/`, `everyday/`, `ssh-and-git/`, `developers/`), self-hosting (`self-host/`), the security overview and the technical design (`security/`), and building, testing, releasing, the app internals, the copy glossary and the logo (`contribute/`). The root `README.md`, `CLAUDE.md` and `CONTRIBUTING.md` stay at the root, where GitHub and agents expect them.

## Develop

Needs Node 24.

```sh
npm ci
npm start          # http://localhost:3000, reloads on save
npm run typecheck
npm run build      # the static site in build/
npm run serve      # serves build/ the way the image does
npm run cli-reference   # regenerates docs/developers/cli-reference.md from hisar's usage text
```

From the repository root, `make test-docs` typechecks, checks that the CLI reference matches `cli/cmd/hisar/testdata/usage.golden`, and builds; `make build-docs` builds. The build fails on a broken link or a page missing from `sidebars.ts`. CI runs the checks and builds the image.

## Layout

| Path | What |
|---|---|
| `docs/` | The pages. `index.mdx` is the front page (`slug: /`). Pages are CommonMark (`.md`); a page that needs JSX, such as Tabs, is `.mdx`. Each page starts with a one-line scope and ends with a "Next:" link. User pages follow the [copy glossary](docs/contribute/copy.md) |
| `docusaurus.config.ts` | Site title, URL, navbar, footer and the `classic` preset: docs at `/`, no blog |
| `sidebars.ts` | One sidebar, written by hand: a new page must be added here (the build fails otherwise) |
| `scripts/cli-reference.mjs` | Writes `docs/developers/cli-reference.md` from `hisar --help`'s golden file; `--check` fails when the page is stale |
| `docusaurus.config.ts`'s `llmsTxtPlugin` | Writes `build/llms.txt`, every page in sidebar order with its description |
| `src/css/custom.css` | Hisar's neutral palette on top of Infima |
| `static/img/` | The logo and favicon from `assets/logo`, and the social card |
| `Dockerfile` | The image: Node builds the site, and unprivileged nginx with its stock configuration serves it on port 8080 |

## Run the image

```sh
docker build -t hisar-docs docs
docker run --rm -p 8082:8080 hisar-docs
```

## Release

`docs` is an app of the Release workflow like `server`: `gh workflow run release.yml -f app=docs -f type=patch` tags `docs-<version>`, pushes `ghcr.io/tosunlab/hisar-docs:<version>` (linux/amd64 and linux/arm64) and, once the publish is approved, points `:latest` and `:<major>.<minor>` at it. See [CI and releases](docs/contribute/ci-and-releases.md). The compose service and nginx server block for docs.tryhisar.com live in the deployment, next to the website's.
