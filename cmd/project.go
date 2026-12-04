package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/flushwhy/fe/internal/version"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type projectStatus struct {
	SchemaVersion int                  `json:"schema_version"`
	FeVersion     string               `json:"fe_version"`
	Project       projectStatusDetails `json:"project"`
}

type projectStatusDetails struct {
	Configured bool   `json:"configured"`
	Root       string `json:"root"`
	ConfigFile string `json:"config_file"`
}

var projectCmd = &cobra.Command{
	Use:   "project",
	Short: "Inspect the current Fe project.",
}

var projectStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show project configuration and Fe status.",
	Long: "Reports the Fe project configuration discovered from the current directory.\n" +
		"Use --json for stable machine-readable output intended for editor integrations.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("get current directory: %w", err)
		}

		status, err := projectStatusFor(viper.ConfigFileUsed(), cwd, version.Current(), cfgFile != "")
		if err != nil {
			return err
		}

		asJSON, err := cmd.Flags().GetBool("json")
		if err != nil {
			return err
		}
		if asJSON {
			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")
			return encoder.Encode(status)
		}

		if !status.Project.Configured {
			fmt.Fprintln(cmd.OutOrStdout(), "No Fe project configuration found.")
			return nil
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Fe %s\n", status.FeVersion)
		fmt.Fprintf(cmd.OutOrStdout(), "Project: %s\n", status.Project.Root)
		fmt.Fprintf(cmd.OutOrStdout(), "Config:  %s\n", status.Project.ConfigFile)
		return nil
	},
}

func projectStatusFor(configPath, cwd, feVersion string, explicitConfig bool) (projectStatus, error) {
	status := projectStatus{
		SchemaVersion: 1,
		FeVersion:     feVersion,
	}
	if configPath == "" {
		return status, nil
	}

	if !filepath.IsAbs(configPath) {
		configPath = filepath.Join(cwd, configPath)
	}
	configPath, err := filepath.Abs(configPath)
	if err != nil {
		return projectStatus{}, fmt.Errorf("resolve project config path: %w", err)
	}

	root, err := filepath.Abs(cwd)
	if err != nil {
		return projectStatus{}, fmt.Errorf("resolve project root: %w", err)
	}

	if !explicitConfig && filepath.Clean(filepath.Dir(configPath)) != filepath.Clean(root) {
		return status, nil
	}

	status.Project = projectStatusDetails{
		Configured: true,
		Root:       root,
		ConfigFile: configPath,
	}
	return status, nil
}

func init() {
	projectStatusCmd.Flags().Bool("json", false, "write machine-readable JSON")
	projectCmd.AddCommand(projectStatusCmd)
	rootCmd.AddCommand(projectCmd)
}
