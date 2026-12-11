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
	{
		version: 4,
		name:    "add_photos_comments_and_recipe_user_interactions",
		up:      addPhotosCommentsAndRecipeUserInteractionsUp,
		down:    addPhotosCommentsAndRecipeUserInteractionsDown,
	},
	{
		version: 5,
		name:    "add_recipe_sections",
		up:      addRecipeSectionsUp,
		down:    addRecipeSectionsDown,
	},
	{6, "add_ingredient_position_and_section", addIngredientPositionAndSectionUp, addIngredientPositionAndSectionDown},
	{
		version: 7,
		name:    "add_macros_to_recipe",
		up:      addMacrosUp,
		down:    addMacrosDown,
	},
	{
		version: 8,
		name:    "add_story_ownership_and_placeholder",
		up:      addStoryOwnershipUp,
		down:    addStoryOwnershipDown,
	},
	{9, "drop_family_name_unique", dropFamilyNameUniqueUp, dropFamilyNameUniqueDown},
	{10, "add_membership_role", addMembershipRoleUp, addMembershipRoleDown},
	{11, "add_password_reset_tokens", addPasswordResetTokensUp, addPasswordResetTokensDown},
	{12, "lowercase_names", lowercaseNamesUp, lowercaseNamesDown},
	{13, "add_recipe_source_external_id", addRecipeSourceExternalIDUp, addRecipeSourceExternalIDDown},
	{14, "add_admin_and_system_flags", addAdminAndSystemFlagsUp, addAdminAndSystemFlagsDown},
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
func (s *goSource) Close() error                         { return nil }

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

// Migration 4 — add_photos_comments_and_recipe_user_interactions

func addPhotosCommentsAndRecipeUserInteractionsUp() string {
	return `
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

ALTER TABLE recipe_user ADD COLUMN IF NOT EXISTS rating        SMALLINT DEFAULT NULL;
ALTER TABLE recipe_user ADD COLUMN IF NOT EXISTS notes         TEXT DEFAULT NULL;
ALTER TABLE recipe_user ADD COLUMN IF NOT EXISTS comment_count INT NOT NULL DEFAULT 0;
ALTER TABLE recipe_user ADD COLUMN IF NOT EXISTS times_cooked  SMALLINT NOT NULL DEFAULT 0;
`
}

func addPhotosCommentsAndRecipeUserInteractionsDown() string {
	return `
ALTER TABLE recipe_user DROP COLUMN IF EXISTS times_cooked;
ALTER TABLE recipe_user DROP COLUMN IF EXISTS comment_count;
ALTER TABLE recipe_user DROP COLUMN IF EXISTS notes;
ALTER TABLE recipe_user DROP COLUMN IF EXISTS rating;
DROP INDEX IF EXISTS idx_comment_author;
DROP INDEX IF EXISTS idx_comment_recipe;
DROP TABLE IF EXISTS comment;
DROP TABLE IF EXISTS recipe_photo;
`
}

// Migration 5 — add_recipe_sections

func addRecipeSectionsUp() string {
	return `
CREATE TABLE recipe_section (
    section_id  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rid         UUID NOT NULL REFERENCES recipe(rid) ON DELETE CASCADE,
    title       TEXT NOT NULL DEFAULT '',
    steps       TEXT[] NOT NULL DEFAULT '{}',
    position    SMALLINT NOT NULL
);
INSERT INTO recipe_section (rid, title, steps, position)
    SELECT rid, '', steps, 0
    FROM recipe
    WHERE steps IS NOT NULL AND array_length(steps, 1) > 0;
ALTER TABLE recipe DROP COLUMN steps;
`
}

func addRecipeSectionsDown() string {
	return `
ALTER TABLE recipe ADD COLUMN steps TEXT[];
UPDATE recipe r SET steps = (
    SELECT steps FROM recipe_section rs
    WHERE rs.rid = r.rid ORDER BY rs.position LIMIT 1
);
DROP TABLE recipe_section;
`
}

// Migration 6 — add_ingredient_position_and_section

func addIngredientPositionAndSectionUp() string {
	return `
ALTER TABLE recipe_ingredient ADD COLUMN IF NOT EXISTS position    SMALLINT NOT NULL DEFAULT 0;
ALTER TABLE recipe_ingredient ADD COLUMN IF NOT EXISTS ing_section TEXT     NOT NULL DEFAULT '';
`
}

func addIngredientPositionAndSectionDown() string {
	return `
ALTER TABLE recipe_ingredient DROP COLUMN IF EXISTS ing_section;
ALTER TABLE recipe_ingredient DROP COLUMN IF EXISTS position;
`
}

// Migration 7 - add in macros fields to recipe

func addMacrosUp() string {
	return `
	ALTER TABLE recipe ADD COLUMN IF NOT EXISTS carbs 		SMALLINT default 0;
	ALTER TABLE recipe ADD COLUMN IF NOT EXISTS proteins 	SMALLINT default 0;
	ALTER TABLE recipe ADD COLUMN IF NOT EXISTS fats 		SMALLINT default 0;
	ALTER TABLE recipe ADD COLUMN IF NOT EXISTS calories 	SMALLINT default 0;
	`
}
func addMacrosDown() string {
	return `
	ALTER TABLE recipe DROP COLUMN IF EXISTS carbs;
	ALTER TABLE recipe DROP COLUMN IF EXISTS proteins;
	ALTER TABLE recipe DROP COLUMN IF EXISTS fats;
	ALTER TABLE recipe DROP COLUMN IF EXISTS calories;
	`
}

// Migration 8 — add_story_ownership_and_placeholder

func addStoryOwnershipUp() string {
	return `
ALTER TABLE story ADD COLUMN IF NOT EXISTS author_uid    UUID REFERENCES users(uid) ON DELETE SET NULL;
ALTER TABLE story ADD COLUMN IF NOT EXISTS updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE story ADD COLUMN IF NOT EXISTS is_placeholder BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE story ADD CONSTRAINT story_name_unique UNIQUE (name);
`
}

func addStoryOwnershipDown() string {
	return `
ALTER TABLE story DROP CONSTRAINT IF EXISTS story_name_unique;
ALTER TABLE story DROP COLUMN IF EXISTS is_placeholder;
ALTER TABLE story DROP COLUMN IF EXISTS updated_at;
ALTER TABLE story DROP COLUMN IF EXISTS author_uid;
`
}

// Migration 9 — drop_family_name_unique

func dropFamilyNameUniqueUp() string {
	return `ALTER TABLE family DROP CONSTRAINT IF EXISTS family_name_unique;`
}
func dropFamilyNameUniqueDown() string {
	return `ALTER TABLE family ADD CONSTRAINT family_name_unique UNIQUE (name);`
}

// Migration 10 — add_membership_role

func addMembershipRoleUp() string {
	return `
ALTER TABLE user_in_family
    ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'member'
        CHECK (role IN ('admin', 'member'));

UPDATE user_in_family uif
SET role = 'admin'
FROM (
    SELECT DISTINCT ON (fid) uid, fid
    FROM user_in_family
    ORDER BY fid, joined_at ASC, uid ASC
) earliest
WHERE uif.uid = earliest.uid AND uif.fid = earliest.fid;
`
}
func addMembershipRoleDown() string {
	return `ALTER TABLE user_in_family DROP COLUMN IF EXISTS role;`
}

// Migration 11 — add_password_reset_tokens

func addPasswordResetTokensUp() string {
	return `
CREATE TABLE IF NOT EXISTS password_reset_token (
    token      TEXT        PRIMARY KEY,
    uid        UUID        NOT NULL REFERENCES users(uid) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    used       BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_prt_uid_active
    ON password_reset_token (uid, created_at)
    WHERE used = FALSE;
`
}

func addPasswordResetTokensDown() string {
	return `DROP TABLE IF EXISTS password_reset_token;`
}

// Migration 12 — lowercase_names
// Normalises stored usernames, family names, ingredient names, and equipment
// names to lowercase, then replaces the case-sensitive UNIQUE constraint on
// users.username with a case-insensitive functional index.
// The Public family is deliberately excluded — it is a reserved name matched
// by exact case throughout the codebase.

func lowercaseNamesUp() string {
	return `
-- Normalise usernames; swap case-sensitive UNIQUE for a functional index.
UPDATE users SET username = LOWER(username);
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_username_key;
CREATE UNIQUE INDEX IF NOT EXISTS users_username_lower_key ON users (LOWER(username));

-- Family names — skip the reserved 'Public' family.
UPDATE family SET name = LOWER(name) WHERE name <> 'Public';

-- Ingredient and equipment legacy rows (new writes are already lowercased in Go).
UPDATE ingredient SET name = LOWER(name);
UPDATE equipment  SET name = LOWER(name);
`
}

func lowercaseNamesDown() string {
	return `
DROP INDEX IF EXISTS users_username_lower_key;
ALTER TABLE users ADD CONSTRAINT users_username_key UNIQUE (username);
`
}

// Migration 13 — add_recipe_source_external_id
//
// Adds provenance columns so recipes pulled from external catalogs (e.g.
// TheMealDB) can be deduped idempotently across repeated cron runs. The unique
// index is partial: it only constrains rows that actually carry provenance,
// leaving user-authored recipes (source/external_id NULL) unaffected.

func addRecipeSourceExternalIDUp() string {
	return `
BEGIN;
ALTER TABLE recipe ADD COLUMN IF NOT EXISTS source      TEXT;
ALTER TABLE recipe ADD COLUMN IF NOT EXISTS external_id TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_recipe_source_external
    ON recipe (source, external_id)
    WHERE source IS NOT NULL AND external_id IS NOT NULL;
COMMIT;`
}

func addRecipeSourceExternalIDDown() string {
	return `
BEGIN;
DROP INDEX IF EXISTS idx_recipe_source_external;
ALTER TABLE recipe DROP COLUMN IF EXISTS external_id;
ALTER TABLE recipe DROP COLUMN IF EXISTS source;
COMMIT;`
}

// Migration 14 — add_admin_and_system_flags
//
// Adds a site-wide admin role (users.is_admin) and explicit system markers
// (users.is_system, family.is_system) so queries can exclude non-human import
// accounts and the reserved Public family without matching on names. The
// UPDATEs are a one-time seed and the only place usernames and family names
// are used as system markers; an UPDATE that matches no rows is a no-op.

func addAdminAndSystemFlagsUp() string {
	return `
BEGIN;
ALTER TABLE users  ADD COLUMN IF NOT EXISTS is_admin  BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users  ADD COLUMN IF NOT EXISTS is_system BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE family ADD COLUMN IF NOT EXISTS is_system BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE users  SET is_admin  = TRUE WHERE username = 'ian-kopke';
UPDATE users  SET is_system = TRUE WHERE username = 'themealdb';
UPDATE family SET is_system = TRUE WHERE name = 'Public';
COMMIT;`
}

func addAdminAndSystemFlagsDown() string {
	return `
BEGIN;
ALTER TABLE family DROP COLUMN IF EXISTS is_system;
ALTER TABLE users  DROP COLUMN IF EXISTS is_system;
ALTER TABLE users  DROP COLUMN IF EXISTS is_admin;
COMMIT;`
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
