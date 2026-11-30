package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/overcumatosis/octdl/internal/env"
	"github.com/overcumatosis/octdl/internal/resolver"
	"github.com/overcumatosis/octdl/internal/state"
	"github.com/spf13/cobra"
)

func newDoctorCmd() *cobra.Command {
	var fixPath bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check the octdl installation and connectivity",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			failures := 0
			warnings := 0
			report := func(status, label, detail string) {
				switch status {
				case "fail":
					failures++
				case "warn":
					warnings++
				}
				fmt.Fprintf(out, "[%s] %s", status, label)
				if detail != "" {
					fmt.Fprintf(out, ": %s", detail)
				}
				fmt.Fprintln(out)
			}

			paths, err := state.DefaultPaths()
			if err != nil {
				return err
			}
			if err := paths.Ensure(); err != nil {
				report("fail", "directories", err.Error())
			} else {
				report("ok", "directories", paths.Home)
			}

			cfg, err := state.LoadOrCreateConfig(paths.Config)
			if err != nil {
				report("fail", "config", err.Error())
			} else {
				report("ok", "config", cfg.SiteURL)
			}

			db, err := state.LoadInstalled(paths.State)
			if err != nil {
				report("fail", "installed state", err.Error())
			} else {
				report("ok", "installed state", fmt.Sprintf("%d package(s)", len(db.Packages)))
			}

			contains, pathErr := env.UserPathContains(paths.Shims)
			if pathErr != nil {
				report("fail", "user PATH", pathErr.Error())
			} else if contains {
				report("ok", "user PATH", paths.Shims)
			} else if fixPath {
				if ensureErr := env.EnsureUserPath(paths.Shims); ensureErr != nil {
					report("warn", "user PATH", ensureErr.Error())
				}
				contains, pathErr = env.UserPathContains(paths.Shims)
				if pathErr != nil {
					report("fail", "user PATH", pathErr.Error())
				} else if contains {
					report("ok", "user PATH", "added "+paths.Shims)
				} else {
					report("fail", "user PATH", "shims directory is still missing")
				}
			} else {
				report("fail", "user PATH", "shims directory is missing; run octdl doctor --fix-path")
			}

			probe := filepath.Join(paths.Home, ".doctor-probe")
			if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
				report("fail", "write access", err.Error())
			} else {
				_ = os.Remove(probe)
				report("ok", "write access", paths.Home)
			}

			r := resolver.New(cfg)
			siteCtx, cancel := context.WithTimeout(context.Background(), cfg.SiteTimeout()+2*time.Second)
			index, siteErr := r.SiteIndex(siteCtx)
			cancel()
			if siteErr != nil {
				report("fail", "site index", siteErr.Error())
			} else {
				report("ok", "site index", fmt.Sprintf("%d package(s)", len(index.Packages)))
			}

			apiCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			limit, apiErr := r.GitHub.RateLimit(apiCtx)
			cancel()
			if apiErr != nil {
				report("fail", "GitHub API", apiErr.Error())
			} else if limit.Resources.Core.Remaining <= 0 {
				reset := time.Unix(limit.Resources.Core.Reset, 0).Local().Format(time.RFC3339)
				report("warn", "GitHub API", "rate limit exhausted; resets at "+reset)
			} else {
				report("ok", "GitHub API", fmt.Sprintf("%d/%d requests remaining", limit.Resources.Core.Remaining, limit.Resources.Core.Limit))
			}
			if os.Getenv("GITHUB_TOKEN") == "" {
				report("warn", "GitHub token", "GITHUB_TOKEN is not set; anonymous limits apply")
			} else {
				report("ok", "GitHub token", "set")
			}

			if failures > 0 {
				return fmt.Errorf("doctor found %d failure(s) and %d warning(s)", failures, warnings)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&fixPath, "fix-path", false, "add the shims directory to the user PATH")
	return cmd
}
