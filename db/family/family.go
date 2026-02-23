package family

import (
	"context"
	"fmt"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

func CreateFamily(conn *pgxpool.Pool, name string) (*models.Family, error) {
	f := &models.Family{}
	err := conn.QueryRow(context.Background(),
		`INSERT INTO family (name) VALUES ($1) RETURNING fid, name, created_at`,
		name,
	).Scan(&f.FID, &f.Name, &f.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create family: %w", err)
	}
	return f, nil
}

func ListFamilies(conn *pgxpool.Pool, uid string) ([]models.Family, error) {
	rows, err := conn.Query(context.Background(),
		`SELECT f.fid, f.name, f.created_at FROM family f
		 JOIN user_in_family uif ON f.fid = uif.fid
		 WHERE uif.uid = $1 ORDER BY f.created_at DESC`,
		uid,
	)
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
	_, err := conn.Exec(context.Background(),
		`INSERT INTO user_in_family (uid, fid) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		userID, familyID,
	)
	return err
}

func GetOrCreatePublicFamily(conn *pgxpool.Pool) (string, error) {
	var fid string
	err := conn.QueryRow(context.Background(),
		`INSERT INTO family (name) VALUES ('Public')
		 ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		 RETURNING fid`,
	).Scan(&fid)
	return fid, err
}

func RemoveMember(conn *pgxpool.Pool, familyID, userID string) error {
	_, err := conn.Exec(context.Background(),
		`DELETE FROM user_in_family WHERE uid = $1 AND fid = $2`,
		userID, familyID,
	)
	return err
}
