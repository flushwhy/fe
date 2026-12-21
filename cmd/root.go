package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/flushwhy/fe/internal/config"
	"github.com/flushwhy/fe/internal/tty"
	"github.com/flushwhy/fe/internal/ui"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:           "fe",
	Short:         "Fe — dev middleware for the awkward parts of shipping software",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if tty.IsInteractive() {
			return tuiCmd.RunE(tuiCmd, args)
		}
		return cmd.Help()
	},
	Long: `Fe is a local CLI and CI-friendly middleware layer.

  Project scaffolding:
    fe init <lang> --name <project>   scaffold a language starter from fe-templates
    fe init --template <id> --name <project>   scaffold from fe-templates
    fe sync [path]                    sync project files and required local tools (local only)
    fe clean [path]                   remove Fe-managed files and registrations
    fe clean --dry-run                preview project cleanup
    fe clean --all                    clean all registered projects
    fe template list                 list available remote templates
    fe template update <id>          refresh a cached template
    fe add <tool>                     wire up LSP/editor tooling (clangd, ols, zls, gopls, luals)
    fe inspect [path]                detect project types and ecosystem markers
    fe project status [--json]       report project context for editor integrations
    fe setup [path]                  check project tool requirements
    fe doctor                         check tools are installed and configs are correct
    fe fix compile-commands [path]    repair C/C++ compilation databases for clangd
    fe update [check]                 check for and install Fe updates using the detected package manager
    fe check [path]                   run available language-aware static analyzers

  Development loop:
    fe watch                          detect a workspace, watch files, and rebuild project changes

  Godot workflow glue:
    fe godot engines                  detect installed Godot versions
    fe godot install                  install the project version if no global match exists
    fe godot install --version 4.4    install a specific stable engine version
    fe godot open [--version 4.x]     open the current project with a matching engine
    fe godot extension (ex|ext)       scaffold, build, and diagnose native extensions
    fe godot doctor                   inspect project and native-extension prerequisites

  O3DE workflow glue:
    fe o3de doctor                    diagnose engine and build prerequisites
    fe o3de find <kind>               find registered and local engines, projects, Gems, templates
    fe o3de project create --path ... create an O3DE project
    fe o3de project register --path . register an existing project
    fe o3de project set-global ...    choose O3DE's default project
    fe o3de engine list               list registered O3DE engines
    fe o3de gem ...                   create, register, enable, or disable Gems
    fe o3de build --build-dir build   build an existing CMake build directory

  Shipping pipeline:
    fe preflight                      inspect toolchains and run configured checks
    fe build                          compile for all configured platforms
    fe pack                           pack sprites into a spritesheet
    fe package                        create a ZIP or tar.gz archive from build artifacts
    fe transcode                      convert audio/video via ffmpeg
    fe bmp                            push builds to itch.io via butler
    fe gumroad release                upload a stable version to its configured Gumroad product
    fe changelog                      generate release notes from Git history and tags
    fe release                        build, pack, optionally package, and publish
    fe release --gumroad              also upload to the configured stable Gumroad product
    fe release --update-repo          also sign the artifacts into a TUF update repository
    fe repo init                      create the signing keys for an update repository
    fe repo publish                   sign build artifacts into the update repository
    fe validate                       pre-flight config and path check

  Interactive:
    fe                                open the interactive dashboard in a terminal
    fe tui                            open the Bubble Tea UI explicitly

Config priority: env vars > .fe.yaml > conventions > defaults`,
}

func Execute() {
	appendExitCodeHelp(rootCmd)
	rootCmd.Long = strings.TrimRight(rootCmd.Long, "\n") + pluginHelpFooter()
	if err := rootCmd.Execute(); err != nil {
		args := os.Args[1:]
		if strings.Contains(err.Error(), "unknown command") && len(args) > 0 {
			found, code, pluginErr := runPlugin(args[0], args[1:], os.Getenv("PATH"), os.Stdin, os.Stdout, os.Stderr)
			if found {
				if pluginErr != nil {
					ui.WriteError(os.Stderr, pluginErr)
				}
				os.Exit(code)
			}
		}
		ui.WriteError(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default: .fe.yaml in cwd or $HOME)")
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		cwd, _ := os.Getwd()
		viper.AddConfigPath(cwd)
		home, _ := os.UserHomeDir()
		if home != "" {
			viper.AddConfigPath(home)
		}
		viper.SetConfigType("yaml")
		viper.SetConfigName(".fe")
	}

	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err == nil {
		fmt.Fprintln(os.Stderr, "config:", viper.ConfigFileUsed())
	}
}

func loadProjectConfig() (*config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, &ui.CommandError{
			Message: "could not load the Fe project configuration",
			Cause:   err,
			Hint:    "check the YAML syntax and field types in .fe.yaml (or the file passed with --config), then run `fe validate`",
		}
	}
	return cfg, nil
}

func appendExitCodeHelp(parent *cobra.Command) {
	for _, child := range parent.Commands() {
		if !child.Hidden && child.Long == "" {
			child.Long = child.Short
		}
		if !child.Hidden && !strings.Contains(child.Long, "Exit codes:") {
			child.Long = strings.TrimRight(child.Long, "\n") + "\n\nExit codes: 0 on success; non-zero when validation or execution fails."
		}
		appendExitCodeHelp(child)
	}
}

func writeJSONEnvelope(cmd *cobra.Command, payload any, label string) error {
	encoder := json.NewEncoder(cmd.OutOrStdout())
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(payload); err != nil {
		return fmt.Errorf("write %s JSON: %w", label, err)
	}
	return nil
}
