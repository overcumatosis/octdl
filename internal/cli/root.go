package cli

import (
	"fmt"
	"os"

	"github.com/overcumatosis/octdl/internal/resolver"
	"github.com/overcumatosis/octdl/internal/state"
	"github.com/spf13/cobra"
)

func Execute(version string) error {
	return newRoot(version).Execute()
}

func newRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Use:           "octdl",
		Short:         "A zero-admin package manager for Windows",
		Long:          "octdl installs portable Windows packages into %USERPROFILE%\\.octdl without administrator rights.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)

	root.AddCommand(
		newInstallCmd(),
		newUninstallCmd(),
		newUpdateCmd(),
		newListCmd(),
		newSearchCmd(),
		newDoctorCmd(),
		newConfigCmd(),
		newVersionCmd(version),
	)
	return root
}

func loadRuntime() (state.Paths, state.Config, *resolver.Resolver, error) {
	paths, err := state.DefaultPaths()
	if err != nil {
		return state.Paths{}, state.Config{}, nil, err
	}
	if err := paths.Ensure(); err != nil {
		return state.Paths{}, state.Config{}, nil, err
	}
	cfg, err := state.LoadOrCreateConfig(paths.Config)
	if err != nil {
		return state.Paths{}, state.Config{}, nil, err
	}
	return paths, cfg, resolver.New(cfg), nil
}

func newVersionCmd(version string) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the octdl version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "octdl %s\n", version)
		},
	}
}
