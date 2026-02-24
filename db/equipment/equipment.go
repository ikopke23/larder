package equipment

import (
	"context"
	"fmt"
	"strings"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sqlGetOrCreateEquipment = `
        INSERT INTO equipment (name) VALUES ($1)
        ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
        RETURNING eid, name`

	sqlListEquipment = `SELECT eid, name FROM equipment ORDER BY name`
)

func GetOrCreateEquipment(conn *pgxpool.Pool, name string) (*models.Equipment, error) {
	eq := &models.Equipment{}
	err := conn.QueryRow(context.Background(), sqlGetOrCreateEquipment,
		strings.ToLower(name),
	).Scan(&eq.EID, &eq.Name)
	if err != nil {
		return nil, fmt.Errorf("get or create equipment: %w", err)
	}
	return eq, nil
}

func ListEquipment(conn *pgxpool.Pool) ([]models.Equipment, error) {
	rows, err := conn.Query(context.Background(), sqlListEquipment)
	if err != nil {
		return nil, fmt.Errorf("list equipment: %w", err)
	}
	defer rows.Close()

	var result []models.Equipment
	for rows.Next() {
		var eq models.Equipment
		if err := rows.Scan(&eq.EID, &eq.Name); err != nil {
			return nil, err
		}
		result = append(result, eq)
	}
	return result, nil
}
