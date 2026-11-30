package cli

import (
	"context"
	"fmt"

	"github.com/overcumatosis/octdl/internal/installer"
	"github.com/spf13/cobra"
)

func newInstallCmd() *cobra.Command {
	var (
		force         bool
		noPath        bool
		noProgress    bool
		extraBinaries []string
	)
	cmd := &cobra.Command{
		Use:   "install <name|owner/repo>",
		Short: "Install a package",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, _, r, err := loadRuntime()
			if err != nil {
				return err
			}
			inst := installer.New(paths, r, cmd.OutOrStdout())
			pkg, err := inst.Install(context.Background(), args[0], installer.Options{
				Force:    force,
				NoPath:   noPath,
				Progress: !noProgress,
				Bins:     extraBinaries,
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Ready: %s %s\n", pkg.Name, pkg.Version)
			if !noPath {
				fmt.Fprintf(cmd.OutOrStdout(), "Shims are in %s\n", paths.Shims)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "reinstall or replace existing shims")
	cmd.Flags().BoolVar(&noPath, "no-path", false, "do not add the shims directory to the user PATH")
	cmd.Flags().BoolVar(&noProgress, "no-progress", false, "disable the download progress bar")
	cmd.Flags().StringSliceVar(&extraBinaries, "bin", nil, "explicit executable name(s) inside the package")
	return cmd
}

func newUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall <name>",
		Short: "Uninstall a package",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, _, r, err := loadRuntime()
			if err != nil {
				return err
			}
			inst := installer.New(paths, r, cmd.OutOrStdout())
			return inst.Uninstall(args[0])
		},
	}
}

func newUpdateCmd() *cobra.Command {
	var (
		all    bool
		force  bool
		noPath bool
	)
	cmd := &cobra.Command{
		Use:   "update [package]",
		Short: "Update one package or all installed packages",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if all && len(args) > 0 {
				return fmt.Errorf("use either a package name or --all, not both")
			}
			if !all && len(args) == 0 {
				return fmt.Errorf("specify a package name or use --all")
			}
			paths, _, r, err := loadRuntime()
			if err != nil {
				return err
			}
			inst := installer.New(paths, r, cmd.OutOrStdout())
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			return inst.Update(context.Background(), name, all, force, noPath)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "update every installed package")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "reinstall even when the version is unchanged")
	cmd.Flags().BoolVar(&noPath, "no-path", false, "do not repair the user PATH")
	return cmd
}
