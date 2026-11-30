package cli

import (
	"context"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newSearchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "search <query>",
		Short: "Search the curated index and GitHub",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, _, r, err := loadRuntime()
			if err != nil {
				return err
			}
			results, err := r.Search(context.Background(), args[0])
			if err != nil {
				return err
			}
			if len(results) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No packages found.")
				return nil
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tSOURCE\tVERSION\tDESCRIPTION")
			for _, result := range results {
				version := result.Version
				if version == "" {
					version = "-"
				}
				description := strings.TrimSpace(result.Description)
				if description == "" {
					description = "-"
				}
				if len(description) > 70 {
					description = description[:67] + "..."
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", result.Name, result.Source.String(), version, description)
			}
			if err := w.Flush(); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "\nInstall with: octdl install <name> or octdl install <owner/repo>")
			return nil
		},
	}
}
