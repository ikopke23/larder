package db

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
)

const createTablesQueries = `
BEGIN;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
	uid             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	username        TEXT NOT NULL UNIQUE,
	email           TEXT NOT NULL UNIQUE,
	password_hash   TEXT NOT NULL,
	password_salt   TEXT NOT NULL,
	created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS family (
	fid         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	name        TEXT NOT NULL,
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
	sid         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	author_uid  UUID NOT NULL,
	name        TEXT NOT NULL,
	body        TEXT NOT NULL,
	created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS recipe (
	rid             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	author_uid      UUID NOT NULL REFERENCES users(uid),
	name            TEXT NOT NULL,
	steps           TEXT[],
	prep_time       SMALLINT,
	cook_time       SMALLINT,
	servings        SMALLINT,
	story_id        UUID REFERENCES story(sid) ON DELETE SET NULL,
	disable_story   BOOLEAN NOT NULL DEFAULT FALSE,
	created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS recipe_ingredient (
	rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	iid         UUID NOT NULL REFERENCES ingredient(iid),
	quantity    NUMERIC,
	unit        TEXT,
	PRIMARY KEY (rid, iid)
);

CREATE TABLE IF NOT EXISTS recipe_equipment (
	rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	eid         UUID NOT NULL REFERENCES equipment(eid),
	PRIMARY KEY (rid, eid)
);

CREATE TABLE IF NOT EXISTS recipe_user (
	rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	uid         UUID NOT NULL REFERENCES users(uid) ON DELETE CASCADE,
	PRIMARY KEY (rid, uid)
);

CREATE TABLE IF NOT EXISTS recipe_family (
	rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
	fid         UUID NOT NULL REFERENCES family(fid) ON DELETE CASCADE,
	PRIMARY KEY (rid, fid)
);

COMMIT;
`

func ConnectToDB() (*pgx.Conn, error) {
	conn, err := pgx.Connect(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		return nil, fmt.Errorf("unable to connect to database: %w", err)
	}
	return conn, nil
}

func InitDB(conn *pgx.Conn) error {
	_, err := conn.Exec(context.Background(), createTablesQueries)
	return err
}
