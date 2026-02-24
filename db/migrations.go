package db

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	migrate "github.com/golang-migrate/migrate/v4"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
)

type migrationDef struct {
	version uint
	name    string
	up      func() string
	down    func() string
}

// migrations is the ordered list of all schema changes.
// Never edit existing entries — append new ones at the bottom.
var migrations = []migrationDef{
	{1, "create_initial_schema", createInitialSchemaUp, createInitialSchemaDown},
	{2, "add_family_name_unique_constraint", addFamilyNameUniqueConstraintUp, addFamilyNameUniqueConstraintDown},
	{
		version: 3,
		name:    "story_author_name",
		up:      storyAuthorNameUp,
		down:    storyAuthorNameDown,
	},
}

// Migration 1 — create_initial_schema

func createInitialSchemaUp() string {
	return `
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
	fid        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	name       TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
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

COMMIT;`
}

func createInitialSchemaDown() string {
	return `
BEGIN;
DROP TABLE IF EXISTS recipe_family;
DROP TABLE IF EXISTS recipe_user;
DROP TABLE IF EXISTS recipe_equipment;
DROP TABLE IF EXISTS recipe_ingredient;
DROP TABLE IF EXISTS recipe;
DROP TABLE IF EXISTS story;
DROP TABLE IF EXISTS equipment;
DROP TABLE IF EXISTS ingredient;
DROP TABLE IF EXISTS user_in_family;
DROP TABLE IF EXISTS family;
DROP TABLE IF EXISTS users;
COMMIT;`
}

// Migration 3 — story_author_name

func storyAuthorNameUp() string {
	return `
        ALTER TABLE story ADD COLUMN author_name TEXT;
        UPDATE story s SET author_name = u.username FROM users u WHERE u.uid = s.author_uid;
        ALTER TABLE story ALTER COLUMN author_name SET NOT NULL;
        ALTER TABLE story DROP COLUMN author_uid;
    `
}

func storyAuthorNameDown() string {
	return `
        ALTER TABLE story ADD COLUMN author_uid UUID;
        ALTER TABLE story DROP COLUMN author_name;
    `
}

// Migration 2 — add_family_name_unique_constraint

func addFamilyNameUniqueConstraintUp() string {
	return `ALTER TABLE family ADD CONSTRAINT family_name_unique UNIQUE (name);`
}

func addFamilyNameUniqueConstraintDown() string {
	return `ALTER TABLE family DROP CONSTRAINT family_name_unique;`
}

// Custom source driver — implements source.Driver over the migrations slice.

var errNotFound = fmt.Errorf("migration not found: %w", os.ErrNotExist)

type goSource struct {
	byVersion map[uint]migrationDef
	versions  []uint // sorted ascending
}

func newGoSource() *goSource {
	s := &goSource{byVersion: make(map[uint]migrationDef)}
	for _, m := range migrations {
		s.byVersion[m.version] = m
		s.versions = append(s.versions, m.version)
	}
	sort.Slice(s.versions, func(i, j int) bool { return s.versions[i] < s.versions[j] })
	return s
}

func (s *goSource) Open(_ string) (source.Driver, error) { return newGoSource(), nil }
func (s *goSource) Close() error                          { return nil }

func (s *goSource) First() (uint, error) {
	if len(s.versions) == 0 {
		return 0, errNotFound
	}
	return s.versions[0], nil
}

func (s *goSource) Prev(version uint) (uint, error) {
	for i, v := range s.versions {
		if v == version {
			if i == 0 {
				return 0, errNotFound
			}
			return s.versions[i-1], nil
		}
	}
	return 0, errNotFound
}

func (s *goSource) Next(version uint) (uint, error) {
	for i, v := range s.versions {
		if v == version {
			if i == len(s.versions)-1 {
				return 0, errNotFound
			}
			return s.versions[i+1], nil
		}
	}
	return 0, errNotFound
}

func (s *goSource) ReadUp(version uint) (io.ReadCloser, string, error) {
	m, ok := s.byVersion[version]
	if !ok {
		return nil, "", errNotFound
	}
	return io.NopCloser(strings.NewReader(m.up())), m.name, nil
}

func (s *goSource) ReadDown(version uint) (io.ReadCloser, string, error) {
	m, ok := s.byVersion[version]
	if !ok {
		return nil, "", errNotFound
	}
	return io.NopCloser(strings.NewReader(m.down())), m.name, nil
}

// RunMigrations opens a database connection and applies all pending migrations.
func RunMigrations() error {
	_ = godotenv.Load() // optional; env vars already set take precedence
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return fmt.Errorf("DATABASE_URL environment variable is not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		return fmt.Errorf("open db for migrations: %w", err)
	}
	defer db.Close()

	dbDriver, err := pgxmigrate.WithInstance(db, &pgxmigrate.Config{})
	if err != nil {
		return fmt.Errorf("create migrate driver: %w", err)
	}

	m, err := migrate.NewWithInstance("go-source", newGoSource(), "pgx5", dbDriver)
	if err != nil {
		return fmt.Errorf("create migrator: %w", err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("run migrations: %w", err)
	}
	return nil
}
