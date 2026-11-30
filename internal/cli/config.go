package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/overcumatosis/octdl/internal/state"
	"github.com/spf13/cobra"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "View or update config.json",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, cfg, err := loadConfigOnly()
			if err != nil {
				return err
			}
			data, err := json.MarshalIndent(cfg, "", "  ")
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "File: %s\n%s\n", paths.Config, data)
			return nil
		},
	}
	cmd.AddCommand(newConfigGetCmd(), newConfigSetCmd(), newConfigPathCmd())
	return cmd
}

func newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Print a configuration value",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, cfg, err := loadConfigOnly()
			if err != nil {
				return err
			}
			switch strings.ToLower(args[0]) {
			case "site_url":
				fmt.Fprintln(cmd.OutOrStdout(), cfg.SiteURL)
			case "default_owners":
				fmt.Fprintln(cmd.OutOrStdout(), strings.Join(cfg.DefaultOwners, ","))
			case "site_timeout_seconds":
				fmt.Fprintln(cmd.OutOrStdout(), cfg.SiteTimeoutSeconds)
			default:
				return fmt.Errorf("unknown config key %q", args[0])
			}
			return nil
		},
	}
}

func newConfigSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Update a configuration value",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, cfg, err := loadConfigOnly()
			if err != nil {
				return err
			}
			switch strings.ToLower(args[0]) {
			case "site_url":
				cfg.SiteURL = strings.TrimSpace(args[1])
			case "default_owners":
				var owners []string
				for _, owner := range strings.Split(args[1], ",") {
					if owner = strings.TrimSpace(owner); owner != "" {
						owners = append(owners, owner)
					}
				}
				cfg.DefaultOwners = owners
			case "site_timeout_seconds":
				value, err := strconv.Atoi(args[1])
				if err != nil {
					return fmt.Errorf("site_timeout_seconds must be a number")
				}
				cfg.SiteTimeoutSeconds = value
			default:
				return fmt.Errorf("unknown config key %q", args[0])
			}
			if err := state.SaveConfig(paths.Config, cfg); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Updated %s\n", strings.ToLower(args[0]))
			return nil
		},
	}
}

func newConfigPathCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Print the config.json path",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := state.DefaultPaths()
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), paths.Config)
			return nil
		},
	}
}

func loadConfigOnly() (state.Paths, state.Config, error) {
	paths, err := state.DefaultPaths()
	if err != nil {
		return state.Paths{}, state.Config{}, err
	}
	if err := paths.Ensure(); err != nil {
		return state.Paths{}, state.Config{}, err
	}
	cfg, err := state.LoadOrCreateConfig(paths.Config)
	if err != nil {
		return state.Paths{}, state.Config{}, err
	}
	return paths, cfg, nil
}
