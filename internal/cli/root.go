package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/overcumatosis/octdl/internal/resolver"
	"github.com/overcumatosis/octdl/internal/selfinstall"
	"github.com/overcumatosis/octdl/internal/state"
	"github.com/overcumatosis/octdl/internal/ui"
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
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("unknown command %q for octdl", args[0])
			}
			if !ui.IsTerminal(cmd.OutOrStdout()) {
				return cmd.Help()
			}
			return firstRun(cmd, version)
		},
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
		newSelfCmd(),
		newVersionCmd(version),
	)
	return root
}

// firstRun is what a user sees after double-clicking octdl.exe. It offers the
// one thing that cannot be automated from outside: putting octdl itself on the
// user PATH.
func firstRun(cmd *cobra.Command, version string) error {
	out := cmd.OutOrStdout()

	status, err := selfinstall.Inspect("")
	if err != nil {
		return err
	}
	if status.Installed && status.RunningThere && status.DirInPath {
		fmt.Fprintf(out, "octdl %s is installed in %s\n\n", version, status.Dir)
		if err := cmd.Help(); err != nil {
			return err
		}
		waitForClose(cmd)
		return nil
	}

	fmt.Fprintf(out, "octdl %s - a zero-admin package manager for Windows\n\n", version)
	fmt.Fprintf(out, "Copy octdl.exe to:\n  %s\n", status.Dir)
	fmt.Fprintln(out, "and add that folder to your user PATH?")
	fmt.Fprintln(out, "No administrator rights are needed, and nothing outside your profile is touched.")
	fmt.Fprint(out, "\nInstall now? [Y/n] ")

	if strings.HasPrefix(strings.ToLower(readLine(cmd)), "n") {
		if err := cmd.Help(); err != nil {
			return err
		}
		waitForClose(cmd)
		return nil
	}

	paths, err := state.DefaultPaths()
	if err != nil {
		return err
	}
	if err := paths.Ensure(); err != nil {
		return err
	}
	if _, err := selfinstall.Install(out, selfinstall.Options{ShimsDir: paths.Shims}); err != nil {
		return err
	}

	fmt.Fprintln(out, "\nInstalled. You can close this window now.")
	waitForClose(cmd)
	return nil
}

func readLine(cmd *cobra.Command) string {
	line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil && line == "" {
		return ""
	}
	return strings.TrimSpace(line)
}

// waitForClose keeps a console opened by double-clicking from vanishing before
// the user can read the result. Consoles shared with an existing terminal are
// left alone.
func waitForClose(cmd *cobra.Command) {
	if !ui.ConsoleIsPrivate() {
		return
	}
	fmt.Fprint(cmd.OutOrStdout(), "Press Enter to close this window...")
	_, _ = bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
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
