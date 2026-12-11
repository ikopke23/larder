# Larder

Go REST API backend for the recipe book application. Handles authentication, recipes, ingredients, equipment, stories, families, comments, and photos.

## Stack

- **Go** with [chi](https://github.com/go-chi/chi) router
- **PostgreSQL** via [pgx/v5](https://github.com/jackc/pgx)
- **JWT** (HS256, 72-hour expiry) with Argon2id password hashing
- **cobra** CLI with `golang-migrate` for schema migrations

## Running

```sh
cd larder
go run . server       # starts on :8080
```

Migrations run automatically on startup.

## Environment Variables

| Variable | Description | Default |
|---|---|---|
| `DATABASE_URL` | PostgreSQL connection string | required |
| `JWT_SECRET` | HS256 signing secret (admin access depends on it; use a long random value) | required |
| `PORT` | Port to listen on | `8080` |

Put these in a `.env` file in `larder/` — it is loaded automatically on startup (env vars already set in the shell take precedence).

## Build & Test

```sh
go build ./...
go vet ./...
go test ./...                           # all tests (requires DATABASE_URL)
go test ./db/recipe/... -v              # single package, verbose
go test ./db/recipe/... -run TestName   # single test
```

## Architecture

**Request flow:** `driver5.pl` style dispatcher → JWT middleware → handler → DB layer

- `cmd/root.go` — cobra command; wires migrations, DB connection, and server startup
- `server/server.go` — router, CORS/JWT middleware, shared helpers (`writeJSON`, `issueToken`, `hashPassword`)
- `server/server_*_handler.go` — one file per domain (auth, recipe, ingredient, equipment, story, family, photo, comment, user, userdata)
- `db/*/` — one package per domain with typed DB queries
- `db/migrations.go` — append-only migration list; never edit existing entries

**Auth:** `getUID(r)` / `getUsername(r)` pull claims from request context after JWT middleware. Use `tryGetUID(r)` for optional auth endpoints.

**Public recipes:** A recipe is public when it belongs to the family named `"Public"`, which is seeded on startup via `GetOrCreatePublicFamily`.
