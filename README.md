# ocreader

Books app for OpenCloud. EPUB files stay in the `Books` folder of the user's personal space; reading metadata and state live in MySQL/MariaDB, PostgreSQL or SQLite. The OpenCloud web extension `web/` is installed as the `books` web app.

![Screenshot](picture.png)

## Features

- Library sidebar with Reading, All books and Finished shelves, plus collapsible Authors, Series, Tags and Languages filters with counts
- Resizable library sidebar (drag the right edge, double-click to reset) and hidden scrollbars
- Grid and list views, search, sorting, continue-reading block and drag-and-drop EPUB upload to `/Books`
- EPUB metadata extraction: title, authors, series, series index, publisher, language, description, ISBN, published date, tags, rating and cover
- Metadata editor, tags, progress, bookmarks, annotations, reading settings and per-user state stored in MySQL/MariaDB, PostgreSQL or SQLite
- Standalone full-page EPUB reader using vendored foliate-js, opened in a new tab from the book details panel
- Paginated and scrolled layouts, themes, typography, margins, columns, search, table of contents and keyboard navigation
- Section documents served from same-origin HTTP URLs through a service worker, so browser translation extensions can inject into the reading iframe

## OpenCloud integration

OpenCloud authenticates requests at its proxy and forwards the authenticated user in `X-Remote-User`; the backend has no login layer. The `books` extension calls `/booksapi/api/...`. The standalone reader uses a 24 hour reader ticket with `/books-reader/api/...`.

`proxy.yaml`:

```yaml
additional_policies:
  - name: default
    routes:
      - endpoint: /booksapi/
        backend: http://ocreader:8097
        remote_user_header: X-Remote-User
        skip_x_access_token: true
      - endpoint: /books-reader/
        backend: http://ocreader:8097
        unprotected: true
```

The web extension is installed as `config/opencloud/apps/books`, served at `/books/`. The standalone reader is served by OpenCloud at `/assets/apps/books/reader/index.html`.

Each OpenCloud user gets isolated tables in the same database using prefixed names (`u_<hash>_books`, `u_<hash>_progress`, `u_<hash>_bookmarks`, `u_<hash>_annotations`, `u_<hash>_settings`). Users are tracked in `ocreader_users`; tables are created lazily on first request.

The reader section service worker requires HTTPS with a valid certificate. It publishes sanitized sections under `/assets/apps/books/reader/__section/` and enforces the section CSP both in the document and on the iframe.

## Environment

| Variable | Default | Description |
| --- | --- | --- |
| `OCREADER_ADDR` | `0.0.0.0:8097` | Listen address |
| `OCREADER_BASE` | `/booksapi` | URL prefix for the backend API |
| `OCREADER_DB` | required | Database URL, see below |

`OCREADER_DB` supports three backends, chosen by URL scheme:

- MySQL/MariaDB: `mysql://user:***@host:3306/database` (or `mariadb://`)
- PostgreSQL: `postgres://user:***@host:5432/database?sslmode=disable` (or `postgresql://`)
- SQLite: `sqlite:///path/to/ocreader.db`, `sqlite:relative/path.db` or `file:...`

SQLite runs purely in Go (no CGO), creates the parent directory, uses WAL mode and stores timestamps as Unix microseconds. Mount a volume for the database file when running in a container.

## Components

- `cmd/ocreader`, `internal/server`, `internal/store` — Go backend and MySQL/PostgreSQL/SQLite storage
- `web/` — Vue 3 extension for OpenCloud plus the standalone reader build
- `deploy/Dockerfile` — multi-stage container image, published to `ghcr.io/sangtd05/ocreader`

## Build

```bash
go build ./cmd/ocreader
go test ./internal/store
cd web && pnpm install && pnpm check:types && pnpm build
```

Store tests always run against SQLite; set `OCREADER_TEST_POSTGRES` and `OCREADER_TEST_MYSQL` to connection URLs to include those backends.

`pnpm build` produces the OpenCloud extension in `web/dist` and the standalone reader in `web/dist/reader`.

## Release

Push a `v*` tag. GitHub Actions builds Linux `amd64`/`arm64` binaries, the `ocreader-web-<tag>.zip` extension bundle and the multi-arch container image `ghcr.io/sangtd05/ocreader:<tag>` plus `:latest`.

To deploy with the compose stack, set `OCREADER_IMAGE` and `OCREADER_DB` in `.env`, install the extension zip under `config/opencloud/apps/books`, then run `podman compose pull && podman compose up -d`.

Browser translation extensions depend on the section service worker. It is active on an HTTPS deployment with a valid certificate and does not register when the browser rejects the development certificate.

## License

Apache-2.0. See `LICENSE`. Vendored foliate-js remains MIT, see `web/src/vendor/foliate-js/LICENSE`.
