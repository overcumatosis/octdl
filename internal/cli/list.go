package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/overcumatosis/octdl/internal/state"
	"github.com/spf13/cobra"
)

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List installed packages",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := state.DefaultPaths()
			if err != nil {
				return err
			}
			db, err := state.LoadInstalled(paths.State)
			if err != nil {
				return err
			}
			packages := db.Sorted()
			if len(packages) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No packages installed.")
				return nil
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tVERSION\tSOURCE\tSHIMS")
			for _, pkg := range packages {
				shims := strings.Join(pkg.Shims, ", ")
				if shims == "" {
					shims = "-"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", pkg.Name, pkg.Version, pkg.Source.String(), shims)
			}
			return w.Flush()
		},
	}
}
