package cmd

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/ikopke23/larder/db"
	dbfamily "github.com/ikopke23/larder/db/family"
	dbstory "github.com/ikopke23/larder/db/story"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/server"
	"github.com/spf13/cobra"
)

var version string

func Execute(v string) {
	version = v
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:   "larder",
	Short: "Larder recipe API server",
	RunE: func(cmd *cobra.Command, args []string) error {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})))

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

		if _, err := dbfamily.GetOrCreatePublicFamily(conn); err != nil {
			return fmt.Errorf("seed public family failed: %w", err)
		}

		placeholder, err := dbstory.GetOrCreatePlaceholderStory(conn)
		if err != nil {
			return fmt.Errorf("seed placeholder story failed: %w", err)
		}

		if err := dbusers.DeleteExpiredResetTokens(conn); err != nil {
			slog.Warn("cleanup expired reset tokens", "err", err)
		}

		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}

		return server.Start(conn, port, placeholder.SID)
	},
}
