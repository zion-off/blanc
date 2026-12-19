---
title: Contributing
summary: Build, test and the rules the code follows.
section: developing
order: 3
---

# Contributing

## Build and test

| Command | Does |
| --- | --- |
| `make build` | Builds the three programs into `bin/` |
| `make test` | `go test -race ./...` |
| `make vet` | Checks `gofmt` and runs `go vet` |
| `make man-lint` | Checks the man page with `groff` |
| `make portability` | Vets the code for macOS and Windows |
| `make install` | Installs the programs and the man page |

The tests use real SQLite files in temporary directories, real child processes for external stores and real shell commands for hooks. Tests that rely on POSIX behavior skip themselves on other platforms through `internal/testsupport`.

## The rules

- Keep types small, with one reason to change. Declare an interface next to the code that uses it. The domain does no I/O.
- Do not write comments that restate the code, and write none in infrastructure code.
- Log what you would want when tracing a production problem: what was opened, restarted, skipped or failed, with the values needed to find it.
- Ship tests with the behavior. A store has to pass the contract suite.
- Update the man page, `blanc --help` and these pages in the same commit as a behavior change. Documentation lives in the `docs/` folder and is the only copy. This site is built from it.

## The documentation site

The files in `docs/*.md` are the pages, and the file name is the address of the page. Each starts with a front-matter block:

```text
---
title: Hooks
summary: Run a shell command when something changes.
section: customizing
order: 1
---
```

`title` appears in the navigation and `summary` describes the page. `section` is the heading it appears under in the sidebar, and `order` sorts it inside that section. The sections and their order are defined in `website/src/docs/sections.ts`; a page with an unknown section fails the build. The site reads the folder when it builds, so adding a page means adding a file.

```sh
cd website
pnpm install
pnpm dev        # http://localhost:5173
pnpm test       # unit tests of the content model and the pages
pnpm lint
pnpm build      # static files in website/dist
```

To publish under a sub-path, set `DOCS_BASE`, for example `DOCS_BASE=/blanc/ pnpm build`. The build also writes `404.html`, a copy of `index.html`, so static hosts that serve a 404 page for unknown paths still open the app.

## Portability

Linux and macOS are supported. The code compiles and vets for Windows, where hooks run through `cmd /C`, but the tests have not been run there. `blanc-store-check` is Unix only.
