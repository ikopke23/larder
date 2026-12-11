package cmd

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/ikopke23/larder/db"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
)

var adminCmd = &cobra.Command{
	Use:   "admin",
	Short: "Manage admin accounts",
}

var adminGrantCmd = &cobra.Command{
	Use:   "grant <username>",
	Short: "Make a user an admin",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withAdminConn(cmd, func(conn *pgxpool.Pool) error {
			return runAdminGrant(conn, os.Stdout, args[0])
		})
	},
}

var adminRevokeCmd = &cobra.Command{
	Use:   "revoke <username>",
	Short: "Remove a user's admin rights (refuses to remove the last admin)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withAdminConn(cmd, func(conn *pgxpool.Pool) error {
			return runAdminRevoke(conn, os.Stdout, args[0])
		})
	},
}

var adminListCmd = &cobra.Command{
	Use:   "list",
	Short: "List admins and their join dates",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return withAdminConn(cmd, func(conn *pgxpool.Pool) error {
			return runAdminList(conn, os.Stdout)
		})
	},
}

// withAdminConn connects to the database and runs fn. It deliberately does
// not run migrations: the server owns the schema. Arguments are already
// validated by now, so runtime errors are printed once by Execute without the
// usage text.
func withAdminConn(cmd *cobra.Command, fn func(conn *pgxpool.Pool) error) error {
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	conn, err := db.ConnectToDB()
	if err != nil {
		return fmt.Errorf("database connection failed: %w", err)
	}
	defer conn.Close()
	return fn(conn)
}

func runAdminGrant(conn *pgxpool.Pool, out io.Writer, username string) error {
	changed, err := dbusers.SetAdmin(conn, username, true)
	switch {
	case errors.Is(err, dbusers.ErrUserNotFound):
		return fmt.Errorf("user %q not found", username)
	case errors.Is(err, dbusers.ErrSystemUser):
		return fmt.Errorf("%q is a system account and cannot be an admin", username)
	case err != nil:
		return fmt.Errorf("grant admin: %w", err)
	}
	if !changed {
		fmt.Fprintf(out, "%s is already an admin\n", username)
		return nil
	}
	slog.Info("admin: granted", "username", username)
	fmt.Fprintf(out, "granted admin to %s\n", username)
	return nil
}

func runAdminRevoke(conn *pgxpool.Pool, out io.Writer, username string) error {
	changed, err := dbusers.SetAdmin(conn, username, false)
	switch {
	case errors.Is(err, dbusers.ErrUserNotFound):
		return fmt.Errorf("user %q not found", username)
	case errors.Is(err, dbusers.ErrLastAdmin):
		return fmt.Errorf("refusing to revoke %q: they are the last admin", username)
	case err != nil:
		return fmt.Errorf("revoke admin: %w", err)
	}
	if !changed {
		fmt.Fprintf(out, "%s is not an admin\n", username)
		return nil
	}
	slog.Info("admin: revoked", "username", username)
	fmt.Fprintf(out, "revoked admin from %s\n", username)
	return nil
}

func runAdminList(conn *pgxpool.Pool, out io.Writer) error {
	admins, err := dbusers.ListAdmins(conn)
	if err != nil {
		return fmt.Errorf("list admins: %w", err)
	}
	if len(admins) == 0 {
		fmt.Fprintln(out, "no admins")
		return nil
	}
	for _, a := range admins {
		fmt.Fprintf(out, "%s\t%s\n", a.Username, a.CreatedAt.Format("2006-01-02"))
	}
	return nil
}

func init() {
	adminCmd.AddCommand(adminGrantCmd, adminRevokeCmd, adminListCmd)
	rootCmd.AddCommand(adminCmd)
}
