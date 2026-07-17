package cmd

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/ikopke23/larder/db"
	"github.com/ikopke23/larder/ingest"
	"github.com/ikopke23/larder/mealdb"
	"github.com/spf13/cobra"
)

var ingestCmd = &cobra.Command{
	Use:   "ingest",
	Short: "Bulk-import recipes from external catalogs",
}

var ingestMealDBCmd = &cobra.Command{
	Use:   "mealdb",
	Short: "Import the TheMealDB catalog (idempotent; safe to run on a schedule)",
	RunE: func(cmd *cobra.Command, args []string) error {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})))

		// Ensure schema is present so a standalone cron run works even if the
		// server hasn't started yet. All steps are idempotent.
		if err := db.RunMigrations(); err != nil {
			return fmt.Errorf("migrations failed: %w", err)
		}
		conn, err := db.ConnectToDB()
		if err != nil {
			return fmt.Errorf("database connection failed: %w", err)
		}
		defer conn.Close()
		if err := db.InitDB(conn); err != nil {
			return fmt.Errorf("schema init failed: %w", err)
		}

		stats, err := ingest.MealDB(cmd.Context(), conn, mealdb.NewClient())
		if err != nil {
			return fmt.Errorf("mealdb import: %w", err)
		}

		fmt.Fprintf(os.Stdout,
			"TheMealDB import: %d categories, %d discovered, %d imported, %d skipped, %d failed\n",
			stats.Categories, stats.Discovered, stats.Imported, stats.Skipped, stats.Failed)
		return nil
	},
}

func init() {
	ingestCmd.AddCommand(ingestMealDBCmd)
	rootCmd.AddCommand(ingestCmd)
}
