package db

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// createTablesSQL defines the final target schema. It is run after migrations
// as an idempotent safety net for any tables that may not yet exist.
// Schema changes (new columns, new tables) must be added as migrations in
// migrations.go — never added directly here.
const createTablesSQL = `
BEGIN;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
	uid             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	username        TEXT NOT NULL UNIQUE,
	email           TEXT NOT NULL UNIQUE,
	password_hash   TEXT NOT NULL,
	password_salt   TEXT NOT NULL,
	is_admin        BOOLEAN NOT NULL DEFAULT FALSE,
	is_system       BOOLEAN NOT NULL DEFAULT FALSE,
	created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS family (
	fid         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	name        TEXT NOT NULL UNIQUE,
	is_system   BOOLEAN NOT NULL DEFAULT FALSE,
	created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS user_in_family (
	uid         UUID NOT NULL REFERENCES users(uid) ON DELETE CASCADE,
	fid         UUID NOT NULL REFERENCES family(fid) ON DELETE CASCADE,
	joined_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	PRIMARY KEY (uid, fid)
);

CREATE TABLE IF NOT EXISTS ingredient (
	iid         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	name        TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS equipment (
	eid         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	name        TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS story (
	sid            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	author_name    TEXT NOT NULL,
	author_uid     UUID REFERENCES users(uid) ON DELETE SET NULL,
	name           TEXT NOT NULL UNIQUE,
	body           TEXT NOT NULL,
	is_placeholder BOOLEAN NOT NULL DEFAULT FALSE,
	created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS recipe (
	rid           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	author_uid    UUID NOT NULL REFERENCES users(uid),
	name          TEXT NOT NULL,
	prep_time     SMALLINT,
	cook_time     SMALLINT,
	servings      SMALLINT,
	calories	  SMALLINT DEFAULT 0,
	carbs 		  SMALLINT DEFAULT 0,
	proteins	  SMALLINT DEFAULT 0,
	fats 		  SMALLINT DEFAULT 0,
	source        TEXT,
	external_id   TEXT,
	story_id      UUID REFERENCES story(sid) ON DELETE SET NULL,
	disable_story BOOLEAN NOT NULL DEFAULT FALSE,
	created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_recipe_source_external
	ON recipe (source, external_id)
	WHERE source IS NOT NULL AND external_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS recipe_section (
	section_id  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	title       TEXT NOT NULL DEFAULT '',
	steps       TEXT[] NOT NULL DEFAULT '{}',
	position    SMALLINT NOT NULL
);

CREATE TABLE IF NOT EXISTS recipe_ingredient (
	rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	iid         UUID NOT NULL REFERENCES ingredient(iid),
	quantity    NUMERIC,
	unit        TEXT,
	position    SMALLINT NOT NULL DEFAULT 0,
	ing_section TEXT     NOT NULL DEFAULT '',
	PRIMARY KEY (rid, iid)
);

CREATE TABLE IF NOT EXISTS recipe_equipment (
	rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	eid         UUID NOT NULL REFERENCES equipment(eid),
	PRIMARY KEY (rid, eid)
);

CREATE TABLE IF NOT EXISTS recipe_user (
	rid           UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	uid           UUID NOT NULL REFERENCES users(uid) ON DELETE CASCADE,
	rating        SMALLINT DEFAULT NULL,
	notes         TEXT DEFAULT NULL,
	comment_count INT NOT NULL DEFAULT 0,
	times_cooked  SMALLINT NOT NULL DEFAULT 0,
	PRIMARY KEY (rid, uid)
);

CREATE TABLE IF NOT EXISTS recipe_family (
	rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	fid         UUID NOT NULL REFERENCES family(fid) ON DELETE CASCADE,
	PRIMARY KEY (rid, fid)
);

CREATE TABLE IF NOT EXISTS recipe_photo (
	pid         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	name        TEXT NOT NULL,
	link        TEXT NOT NULL,
	uploaded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS comment (
	cid        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	recipe_uid UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	author_uid UUID NOT NULL REFERENCES users(uid) ON DELETE CASCADE,
	body       TEXT NOT NULL,
	parent_cid UUID REFERENCES comment(cid) ON DELETE CASCADE,
	hidden     BOOLEAN NOT NULL DEFAULT FALSE,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_comment_recipe ON comment(recipe_uid);
CREATE INDEX IF NOT EXISTS idx_comment_author ON comment(author_uid);

COMMIT;
`

func ConnectToDB() (*pgxpool.Pool, error) {
	_ = godotenv.Load() // optional; env vars already set take precedence
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL environment variable is not set")
	}
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		return nil, fmt.Errorf("unable to connect to database: %w", err)
	}
	return pool, nil
}

func InitDB(pool *pgxpool.Pool) error {
	if _, err := pool.Exec(context.Background(), createTablesSQL); err != nil {
		return fmt.Errorf("create tables: %w", err)
	}
	return nil
}
