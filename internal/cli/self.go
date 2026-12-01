package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/overcumatosis/octdl/internal/selfinstall"
	"github.com/overcumatosis/octdl/internal/state"
	"github.com/spf13/cobra"
)

func newSelfCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "self",
		Short: "Install, inspect or remove octdl itself",
		Long: "self copies octdl.exe into a stable per-user folder and keeps it on\n" +
			"the user PATH, so it can be started by name without admin rights.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSelfStatus(cmd, "")
		},
	}
	cmd.AddCommand(newSelfInstallCmd(), newSelfStatusCmd(), newSelfUninstallCmd())
	return cmd
}

func newSelfInstallCmd() *cobra.Command {
	var (
		dir    string
		noPath bool
	)
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Copy octdl.exe to a per-user folder and add it to PATH",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			paths, err := state.DefaultPaths()
			if err != nil {
				return err
			}
			if err := paths.Ensure(); err != nil {
				return err
			}
			target, err := knownSelfDir(dir)
			if err != nil {
				return err
			}
			status, err := selfinstall.Install(out, selfinstall.Options{
				Dir:      target,
				ShimsDir: paths.Shims,
				NoPath:   noPath,
			})
			if err != nil {
				return err
			}
			if err := rememberSelfDir(status.Dir); err != nil {
				fmt.Fprintf(out, "warning: could not save the install folder in config.json: %v\n", err)
			}
			if noPath {
				fmt.Fprintf(out, "octdl.exe is ready: %s\n", status.InstalledExe)
				fmt.Fprintf(out, "Add %s to PATH later with: octdl self install\n", status.Dir)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "target folder (default %LOCALAPPDATA%\\Programs\\octdl)")
	cmd.Flags().BoolVar(&noPath, "no-path", false, "do not modify the user PATH")
	return cmd
}

func newSelfStatusCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show where octdl is installed and whether it is on PATH",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSelfStatus(cmd, dir)
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "folder to inspect (default: the recorded install folder)")
	return cmd
}

func newSelfUninstallCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove octdl from the user PATH and delete its folder",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := knownSelfDir(dir)
			if err != nil {
				return err
			}
			if err := selfinstall.Uninstall(cmd.OutOrStdout(), selfinstall.Options{Dir: target}); err != nil {
				return err
			}
			_ = rememberSelfDir("")
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "installed folder to remove (default: the recorded install folder)")
	return cmd
}

func runSelfStatus(cmd *cobra.Command, dir string) error {
	out := cmd.OutOrStdout()
	target, err := knownSelfDir(dir)
	if err != nil {
		return err
	}
	status, err := selfinstall.Inspect(target)
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "Running from:   %s\n", status.Executable)
	fmt.Fprintf(out, "Install folder: %s\n", status.Dir)
	if status.Installed {
		fmt.Fprintf(out, "Installed exe:  %s\n", status.InstalledExe)
	} else {
		fmt.Fprintln(out, "Installed exe:  not found")
	}
	fmt.Fprintf(out, "Folder on PATH: %s\n", yesNo(status.DirInPath))
	if status.ShimsDir != "" {
		fmt.Fprintf(out, "Shims folder:   %s (on PATH: %s)\n", status.ShimsDir, yesNo(status.ShimsInPath))
	}

	switch {
	case !status.Installed:
		fmt.Fprintln(out, "\nRun \"octdl self install\" to add octdl to your PATH.")
	case !status.DirInPath:
		fmt.Fprintln(out, "\nThe install folder is missing from PATH. Run \"octdl self install\" to repair it.")
	case !status.RunningThere:
		fmt.Fprintf(out, "\nYou are running %s; the copy on PATH is %s\n", status.Executable, status.InstalledExe)
	}
	return nil
}

// knownSelfDir prefers the command line, then the folder recorded by an
// earlier "self install --dir", and finally the default location.
func knownSelfDir(flagValue string) (string, error) {
	if strings.TrimSpace(flagValue) != "" {
		return flagValue, nil
	}
	_, cfg, err := loadConfigOnly()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(cfg.SelfDir) != "" {
		return cfg.SelfDir, nil
	}
	return "", nil
}

// rememberSelfDir stores a non-default install folder so status and uninstall
// find it again. The default folder is stored as an empty value.
func rememberSelfDir(dir string) error {
	paths, cfg, err := loadConfigOnly()
	if err != nil {
		return err
	}
	value := dir
	if dir != "" {
		if def, defErr := selfinstall.DefaultDir(); defErr == nil {
			if strings.EqualFold(filepath.Clean(def), filepath.Clean(dir)) {
				value = ""
			}
		}
	}
	if cfg.SelfDir == value {
		return nil
	}
	cfg.SelfDir = value
	return state.SaveConfig(paths.Config, cfg)
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
