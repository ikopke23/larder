package family

import (
	"context"
	"fmt"
	"strings"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sqlCreateFamily = `INSERT INTO family (name) VALUES ($1) RETURNING fid, name, created_at`

	sqlListFamilies = `
        SELECT f.fid, f.name, f.created_at FROM family f
        JOIN user_in_family uif ON f.fid = uif.fid
        WHERE uif.uid = $1 ORDER BY f.created_at DESC`

	sqlListFamiliesWithMeta = `
        SELECT f.fid, f.name,
            COUNT(DISTINCT uif2.uid) AS member_count,
            COUNT(DISTINCT rf.rid) AS recipe_count,
            uif.role AS my_role
        FROM family f
        JOIN user_in_family uif ON f.fid = uif.fid AND uif.uid = $1
        JOIN user_in_family uif2 ON f.fid = uif2.fid
        LEFT JOIN recipe_family rf ON f.fid = rf.fid
        WHERE f.name != 'Public'
        GROUP BY f.fid, f.name, uif.role
        ORDER BY f.created_at DESC`

	sqlListFamilyMembers = `
        SELECT u.uid, u.username, $1::uuid AS fid, uif.role,
            COUNT(rf.rid) AS recipe_count
        FROM user_in_family uif
        JOIN users u ON uif.uid = u.uid
        LEFT JOIN recipe_family rf ON rf.fid = uif.fid AND rf.rid IN (
            SELECT rid FROM recipe WHERE author_uid = u.uid
        )
        WHERE uif.fid = $1
        GROUP BY u.uid, u.username, uif.role, uif.joined_at
        ORDER BY uif.joined_at ASC`

	sqlAddMember = `INSERT INTO user_in_family (uid, fid) VALUES ($1, $2) ON CONFLICT DO NOTHING`

	sqlAddMemberWithRole = `INSERT INTO user_in_family (uid, fid, role) VALUES ($1, $2, $3) ON CONFLICT (uid, fid) DO NOTHING`

	sqlUpdateMemberRole = `UPDATE user_in_family SET role = $3 WHERE fid = $1 AND uid = $2`

	sqlCountAdmins = `SELECT COUNT(*) FROM user_in_family WHERE fid = $1 AND role = 'admin'`

	sqlGetMemberRole = `SELECT role FROM user_in_family WHERE fid = $1 AND uid = $2`

	sqlRemoveMemberRecipesFromFamily = `DELETE FROM recipe_family WHERE fid = $1 AND rid IN (SELECT rid FROM recipe WHERE author_uid = $2)`

	sqlRenameFamily = `UPDATE family SET name = $2 WHERE fid = $1 RETURNING fid, name, created_at`

	sqlDeleteFamily = `DELETE FROM family WHERE fid = $1`

	sqlGetPublicFamily = `SELECT fid FROM family WHERE name = 'Public' LIMIT 1`

	sqlInsertPublicFamily = `INSERT INTO family (name, is_system) VALUES ('Public', TRUE) RETURNING fid`

	sqlMarkFamilySystem = `UPDATE family SET is_system = TRUE WHERE fid = $1 AND NOT is_system`

	sqlRemoveMember = `DELETE FROM user_in_family WHERE uid = $1 AND fid = $2`
)

func CreateFamily(conn *pgxpool.Pool, name string) (*models.Family, error) {
	f := &models.Family{}
	err := conn.QueryRow(context.Background(), sqlCreateFamily,
		strings.ToLower(name),
	).Scan(&f.FID, &f.Name, &f.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create family: %w", err)
	}
	return f, nil
}

func ListFamilies(conn *pgxpool.Pool, uid string) ([]models.Family, error) {
	rows, err := conn.Query(context.Background(), sqlListFamilies, uid)
	if err != nil {
		return nil, fmt.Errorf("list families: %w", err)
	}
	defer rows.Close()

	var result []models.Family
	for rows.Next() {
		var f models.Family
		if err := rows.Scan(&f.FID, &f.Name, &f.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, nil
}

func AddMember(conn *pgxpool.Pool, familyID, userID string) error {
	_, err := conn.Exec(context.Background(), sqlAddMember, userID, familyID)
	return err
}

// GetOrCreatePublicFamily returns the fid of the reserved Public family,
// creating it if absent. It is the seeding path, so the lookup matches by name;
// the family is marked is_system, including an existing row that predates the
// flag.
func GetOrCreatePublicFamily(conn *pgxpool.Pool) (string, error) {
	var fid string
	err := conn.QueryRow(context.Background(), sqlGetPublicFamily).Scan(&fid)
	if err == nil {
		if _, err := conn.Exec(context.Background(), sqlMarkFamilySystem, fid); err != nil {
			return "", fmt.Errorf("mark public family system: %w", err)
		}
		return fid, nil
	}
	err = conn.QueryRow(context.Background(), sqlInsertPublicFamily).Scan(&fid)
	if err != nil {
		return "", fmt.Errorf("get or create public family: %w", err)
	}
	return fid, nil
}

func RemoveMember(conn *pgxpool.Pool, familyID, userID string) error {
	_, err := conn.Exec(context.Background(), sqlRemoveMember, userID, familyID)
	return err
}

func ListFamiliesWithMeta(conn *pgxpool.Pool, uid string) ([]models.FamilyWithMeta, error) {
	rows, err := conn.Query(context.Background(), sqlListFamiliesWithMeta, uid)
	if err != nil {
		return nil, fmt.Errorf("list families with meta: %w", err)
	}
	defer rows.Close()

	var result []models.FamilyWithMeta
	for rows.Next() {
		var f models.FamilyWithMeta
		if err := rows.Scan(&f.FID, &f.Name, &f.MemberCount, &f.RecipeCount, &f.MyRole); err != nil {
			return nil, fmt.Errorf("list families with meta: scan: %w", err)
		}
		result = append(result, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list families with meta: iterate: %w", err)
	}
	return result, nil
}

func ListFamilyMembers(conn *pgxpool.Pool, fid string) ([]models.FamilyMember, error) {
	rows, err := conn.Query(context.Background(), sqlListFamilyMembers, fid)
	if err != nil {
		return nil, fmt.Errorf("list family members: %w", err)
	}
	defer rows.Close()

	var result []models.FamilyMember
	for rows.Next() {
		var m models.FamilyMember
		if err := rows.Scan(&m.UID, &m.Username, &m.FID, &m.Role, &m.RecipeCount); err != nil {
			return nil, fmt.Errorf("list family members: scan: %w", err)
		}
		result = append(result, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list family members: iterate: %w", err)
	}
	return result, nil
}

func AddMemberWithRole(conn *pgxpool.Pool, fid, uid, role string) error {
	_, err := conn.Exec(context.Background(), sqlAddMemberWithRole, uid, fid, role)
	if err != nil {
		return fmt.Errorf("add member with role: %w", err)
	}
	return nil
}

func UpdateMemberRole(conn *pgxpool.Pool, fid, uid, role string) error {
	_, err := conn.Exec(context.Background(), sqlUpdateMemberRole, fid, uid, role)
	if err != nil {
		return fmt.Errorf("update member role: %w", err)
	}
	return nil
}

func CountAdmins(conn *pgxpool.Pool, fid string) (int, error) {
	var count int
	err := conn.QueryRow(context.Background(), sqlCountAdmins, fid).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count admins: %w", err)
	}
	return count, nil
}

func GetMemberRole(conn *pgxpool.Pool, fid, uid string) (string, error) {
	var role string
	err := conn.QueryRow(context.Background(), sqlGetMemberRole, fid, uid).Scan(&role)
	if err != nil {
		return "", fmt.Errorf("get member role: %w", err)
	}
	return role, nil
}

func RemoveMemberRecipesFromFamily(conn *pgxpool.Pool, fid, uid string) error {
	_, err := conn.Exec(context.Background(), sqlRemoveMemberRecipesFromFamily, fid, uid)
	if err != nil {
		return fmt.Errorf("remove member recipes from family: %w", err)
	}
	return nil
}

func RenameFamily(conn *pgxpool.Pool, fid, name string) (*models.Family, error) {
	f := &models.Family{}
	err := conn.QueryRow(context.Background(), sqlRenameFamily, fid, strings.ToLower(name)).
		Scan(&f.FID, &f.Name, &f.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("rename family: %w", err)
	}
	return f, nil
}

func DeleteFamily(conn *pgxpool.Pool, fid string) error {
	_, err := conn.Exec(context.Background(), sqlDeleteFamily, fid)
	if err != nil {
		return fmt.Errorf("delete family: %w", err)
	}
	return nil
}
