# cs2browser web

| Folder   | What |
| -------- | ---- |
| `server` | Go server on [minato](https://github.com/swiftly-headquarters/minato), set up from the [Kura](https://github.com/swiftly-headquarters/kura) `web` template. One binary serves REST, gRPC and gRPC-web on one port, plus the built web app with each page's title and description filled in. |
| `web`    | React app built with Vite and React Router. It calls the server through the gRPC-web client in `web/src/lib/sdk`, which is generated from `server/api.proto`. |

## Public REST API

These keep the paths, query parameters and JSON of the old Next.js routes:

- `GET /api/servers`, `GET /api/server`, `GET /api/filters`, `GET /api/location`
- `GET /api/banners/{serverid}/big` and `/small`, plus `/banners/{serverid}/big.png` and `small.png`

The spec is at `/openapi.json` and the docs page at `/docs`. The site's own routes live under `/api/site/*` and are gRPC methods of `cs2browser.v1.App` (contract at `/api.proto`). Admin routes take `Authorization: Bearer $ADMIN_PASSWORD`.

## Environment

| Variable | Meaning |
| -------- | ------- |
| `DATABASE_URL` | Postgres |
| `CACHE_URL`, `QUERY_CACHE_KEY`, `RATELIMITS_CACHE_KEY` | Redis and the key names (the same ones the Next.js backend used) |
| `GEOIP_SERVICE_HOST`, `GEOIP_SERVICE_PORT`, `GEOIP_SERVICE_TIMEOUT_MS`, `GEOIP_SERVICE_POOL_SIZE` | GeoIP service |
| `ADMIN_PASSWORD` | Admin routes |
| `PORT` | Listen port, default 8080 |
| `VITE_SITE_VARIANT` | Build time, in `web`: site variant, default `cs2` |

The server trusts `cf-connecting-ip`, `x-forwarded-for` and `x-real-ip` for the client IP, so run it behind Cloudflare or a proxy that sets them.

## Development

```bash
kura dev                         # Vite and the server together; open http://localhost:8080
```

Without Kura: `pnpm dev` in `web` and `go run . -dev` in `server`. After changing routes in `server/`, regenerate the contract and the client and commit both (`kura dev` does this on save):

```bash
cd web && pnpm sdk               # writes server/api.proto and web/src/lib/sdk
cd server && go test ./...
```

Page titles and descriptions are defined once, in `server/seo.go`. The server writes them into `index.html` for crawlers and link previews, and the app fetches them when it changes page. `robots.txt` and `sitemap.xml` are served from there too.

## Production

```bash
cd web && pnpm build             # into server/dist/web, embedded in the binary
go build -o out ./server         # one binary: the app, REST, gRPC and gRPC-web
```

`railpack.json` does the same in [Railpack](https://railpack.com); `kura build` runs it.
