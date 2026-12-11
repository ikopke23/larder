// Package admin holds the read-only queries behind the site admin page. System
// rows are identified only by their is_system flags. The functions take a
// dbtx.Querier (a *pgxpool.Pool in the server) so tests can run them inside a
// snapshot transaction on the shared test database.
package admin

import (
	"context"
	"fmt"

	"github.com/ikopke23/larder/db/dbtx"
	"github.com/ikopke23/larder/models"
)

const (
	sqlUserMetrics = `
        SELECT count(*) FILTER (WHERE NOT is_system),
               count(*) FILTER (WHERE NOT is_system AND created_at >= now() - interval '7 days'),
               count(*) FILTER (WHERE NOT is_system AND created_at >= now() - interval '30 days')
        FROM users`

	sqlRecipeMetrics = `
        SELECT count(*) FILTER (WHERE NOT u.is_system),
               count(*) FILTER (WHERE NOT u.is_system AND r.created_at >= now() - interval '7 days'),
               count(*) FILTER (WHERE NOT u.is_system AND r.created_at >= now() - interval '30 days'),
               count(*) FILTER (WHERE u.is_system),
               count(*) FILTER (WHERE u.is_system AND r.created_at >= now() - interval '7 days'),
               count(*) FILTER (WHERE u.is_system AND r.created_at >= now() - interval '30 days')
        FROM recipe r
        JOIN users u ON u.uid = r.author_uid`

	sqlFamilyMetrics = `SELECT count(*) FROM family WHERE NOT is_system`

	sqlCountUsers = `SELECT count(*) FROM users`

	sqlListUsers = `
        SELECT uid, username, created_at, is_admin, is_system
        FROM users
        ORDER BY created_at DESC, uid
        LIMIT $1 OFFSET $2`

	sqlCountFamilies = `SELECT count(*) FROM family`

	sqlListFamilies = `
        SELECT f.fid, f.name, f.created_at, f.is_system,
               (SELECT count(*) FROM user_in_family uif WHERE uif.fid = f.fid) AS member_count,
               (SELECT count(*) FROM recipe_family rf WHERE rf.fid = f.fid) AS recipe_count
        FROM family f
        ORDER BY f.created_at DESC, f.fid
        LIMIT $1 OFFSET $2`
)

// GetMetrics returns the site-wide usage counts, excluding system users and
// families and splitting recipes into user-created and imported.
func GetMetrics(conn dbtx.Querier) (*models.AdminMetrics, error) {
	ctx := context.Background()
	m := &models.AdminMetrics{}
	if err := conn.QueryRow(ctx, sqlUserMetrics).
		Scan(&m.Users.Total, &m.Users.Last7d, &m.Users.Last30d); err != nil {
		return nil, fmt.Errorf("admin user metrics: %w", err)
	}
	if err := conn.QueryRow(ctx, sqlRecipeMetrics).Scan(
		&m.UserRecipes.Total, &m.UserRecipes.Last7d, &m.UserRecipes.Last30d,
		&m.ImportedRecipes.Total, &m.ImportedRecipes.Last7d, &m.ImportedRecipes.Last30d,
	); err != nil {
		return nil, fmt.Errorf("admin recipe metrics: %w", err)
	}
	if err := conn.QueryRow(ctx, sqlFamilyMetrics).Scan(&m.Families.Total); err != nil {
		return nil, fmt.Errorf("admin family metrics: %w", err)
	}
	return m, nil
}

// ListUsers returns one page of users, newest first, and the total number of
// users (system accounts included).
func ListUsers(conn dbtx.Querier, offset, limit int) ([]models.AdminUser, int, error) {
	ctx := context.Background()
	var total int
	if err := conn.QueryRow(ctx, sqlCountUsers).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("admin count users: %w", err)
	}

	rows, err := conn.Query(ctx, sqlListUsers, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("admin list users: %w", err)
	}
	defer rows.Close()

	var users []models.AdminUser
	for rows.Next() {
		var u models.AdminUser
		if err := rows.Scan(&u.UID, &u.Username, &u.CreatedAt, &u.IsAdmin, &u.IsSystem); err != nil {
			return nil, 0, fmt.Errorf("admin scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("admin list users: %w", err)
	}
	return users, total, nil
}

// ListFamilies returns one page of families, newest first, with member and
// recipe counts, and the total number of families (system families included).
func ListFamilies(conn dbtx.Querier, offset, limit int) ([]models.AdminFamily, int, error) {
	ctx := context.Background()
	var total int
	if err := conn.QueryRow(ctx, sqlCountFamilies).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("admin count families: %w", err)
	}

	rows, err := conn.Query(ctx, sqlListFamilies, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("admin list families: %w", err)
	}
	defer rows.Close()

	var families []models.AdminFamily
	for rows.Next() {
		var f models.AdminFamily
		if err := rows.Scan(&f.FID, &f.Name, &f.CreatedAt, &f.IsSystem, &f.MemberCount, &f.RecipeCount); err != nil {
			return nil, 0, fmt.Errorf("admin scan family: %w", err)
		}
		families = append(families, f)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("admin list families: %w", err)
	}
	return families, total, nil
}
