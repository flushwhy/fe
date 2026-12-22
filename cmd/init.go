package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/flushwhy/fe/internal/build"
	projectinspect "github.com/flushwhy/fe/internal/inspect"
	"github.com/flushwhy/fe/internal/scaffold"
	"github.com/flushwhy/fe/internal/tty"
	"github.com/flushwhy/fe/internal/ui"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var initCmd = &cobra.Command{
	Use:   "init [lang] --name <project>",
	Short: "Scaffold a new project for a given language.",
	Long: fmt.Sprintf(`Creates a new project directory with language-appropriate structure,
build files, and editor/LSP config stubs.

Supported languages: %s

Examples:
  fe init odin --name mygame
  fe init c --name mylib
  fe init cpp --name myengine
  fe init zig --name mytool
  fe init go --name myapp --module github.com/you/myapp
  fe init --template cpp-raylib-xmake --name mygame
  fe init --detect --dry-run
  fe init --detect --force

--detect writes a minimal, pinned .fe.yaml from root build/test markers.
Named templates are downloaded from https://github.com/flushwhy/fe-templates and cached locally.
List available templates with: fe template list
Refresh a cached template with: fe template update <template-id>

Run fe init with no arguments in a terminal for an interactive setup.`, supportedLangs()),
	Args: func(cmd *cobra.Command, args []string) error {
		templateID, _ := cmd.Flags().GetString("template")
		fromExisting, _ := cmd.Flags().GetBool("from-existing")
		detect, _ := cmd.Flags().GetBool("detect")
		if detect {
			if len(args) > 0 || templateID != "" || fromExisting {
				return fmt.Errorf("--detect cannot be combined with a language, --template, or --from-existing")
			}
			return nil
		}
		if fromExisting {
			if len(args) > 0 {
				return fmt.Errorf("--from-existing does not accept a language or template")
			}
			return nil
		}
		if templateID != "" {
			if len(args) > 0 {
				return fmt.Errorf("provide either a language or --template, not both")
			}
			return nil
		}
		if len(args) > 1 || (len(args) == 0 && !tty.IsInteractive()) {
			return fmt.Errorf("provide a language, or run 'fe init' in an interactive terminal")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		fromExisting, _ := cmd.Flags().GetBool("from-existing")
		detect, _ := cmd.Flags().GetBool("detect")
		if detect {
			force, _ := cmd.Flags().GetBool("force")
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			content, err := detectedProjectConfig(".")
			if err != nil {
				return err
			}
			if dryRun {
				_, err = fmt.Fprint(cmd.OutOrStdout(), content)
				return err
			}
			if err := writeDetectedProjectConfig(".fe.yaml", content, force); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Created pinned .fe.yaml from root project detection.")
			return nil
		}
		if fromExisting {
			force, _ := cmd.Flags().GetBool("force")
			path := ".fe.yaml"
			if _, err := os.Stat(path); err == nil && !force {
				return fmt.Errorf(".fe.yaml already exists; use --force to overwrite it")
			}
			report, err := projectinspect.Inspect(".")
			if err != nil {
				return err
			}
			var b strings.Builder
			b.WriteString("# fe configuration (v1)\n# JSON Schema: https://flushwhy.com/schemas/fe.schema.json\n\n")
			b.WriteString("build:\n  output_dir: builds\n  targets:\n")
			if len(report.Suggestions) == 0 {
				b.WriteString("    []\n")
			} else {
				for _, suggestion := range report.Suggestions {
					fmt.Fprintf(&b, "    - name: %s\n      platform: %s\n      cmd: %q\n", strings.ToLower(suggestion.ProjectType)+"-build", strings.ToLower(strings.ReplaceAll(suggestion.ProjectType, "/", "-")), suggestion.Command+" "+strings.Join(suggestion.Args, " "))
				}
			}
			b.WriteString("\nrelease:\n  version: \"\"\n")
			if err := os.WriteFile(path, []byte(b.String()), 0644); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Created .fe.yaml from project inspection.")
			return nil
		}
		templateID, _ := cmd.Flags().GetString("template")
		lang := scaffold.Lang("")
		reader := bufio.NewReader(cmd.InOrStdin())

		if len(args) > 0 {
			lang = scaffold.Lang(strings.ToLower(args[0]))
		} else if templateID == "" {
			var err error
			lang, err = promptInitLanguage(reader, cmd.OutOrStdout())
			if err != nil {
				return err
			}
		}

		name, _ := cmd.Flags().GetString("name")
		module, _ := cmd.Flags().GetString("module")
		defaultName := string(lang) + "-project"
		if templateID != "" {
			defaultName = templateID + "-project"
		}
		if name == "" {
			name = defaultName
			if tty.IsInteractive() {
				var err error
				name, err = promptProjectName(reader, cmd.OutOrStdout(), defaultName)
				if err != nil {
					return err
				}
			}
		}

		remoteURL := viper.GetString("templates.source")
		if err := scaffold.Init(scaffold.Options{
			Lang:       lang,
			Name:       name,
			Module:     module,
			RemoteURL:  remoteURL,
			TemplateID: templateID,
		}); err != nil {
			return err
		}
		if isCI() {
			return nil
		}
		_, err := syncProjectRoot(name)
		return err
	},
}

func init() {
	rootCmd.AddCommand(initCmd)

	initCmd.Flags().String("name", "", "project name / directory to create")
	initCmd.Flags().String("module", "", "Go module path (go only, e.g. github.com/you/myapp)")
	initCmd.Flags().String("template", "", "named template ID from flushwhy/fe-templates")
	initCmd.Flags().Bool("from-existing", false, "create a starter .fe.yaml for the current project")
	initCmd.Flags().Bool("force", false, "overwrite an existing .fe.yaml when using --from-existing or --detect")
	initCmd.Flags().Bool("detect", false, "detect root build and test commands and generate a pinned .fe.yaml")
	initCmd.Flags().Bool("dry-run", false, "print generated .fe.yaml without writing it (with --detect)")
}

func writeDetectedProjectConfig(path, content string, force bool) error {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("%s exists but is not a regular file; refusing to replace it", path)
		}
		if !force {
			return fmt.Errorf("%s already exists; use --force to overwrite it", path)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func detectedProjectConfig(root string) (string, error) {
	buildDetection, err := build.DetectBuildCommand(root)
	if err != nil {
		return "", err
	}
	if buildDetection == nil {
		return "", fmt.Errorf("no supported root build marker detected; cannot generate pinned build config")
	}
	checkDetection, err := build.DetectCheckCommand(root)
	if err != nil {
		return "", err
	}
	absRoot, absErr := filepath.Abs(root)
	if absErr != nil {
		return "", fmt.Errorf("resolve project root: %w", absErr)
	}
	name := filepath.Base(absRoot)
	gitRemote := exec.Command("git", "remote", "get-url", "origin")
	gitRemote.Dir = absRoot
	if remote, remoteErr := gitRemote.Output(); remoteErr == nil {
		value := strings.TrimSpace(string(remote))
		value = strings.TrimSuffix(value, ".git")
		if slash := strings.LastIndexAny(value, "/:"); slash >= 0 && slash+1 < len(value) {
			name = value[slash+1:]
		}
	}
	buildArgs := append([]string{buildDetection.Command}, buildDetection.Args...)
	var out strings.Builder
	fmt.Fprintf(&out, "project:\n  name: %s\n\nbuild:\n  targets:\n    - name: detected-build\n      cmd: %s\n", strconv.Quote(name), strconv.Quote(strings.Join(buildArgs, " ")))
	if checkDetection != nil {
		fmt.Fprintf(&out, "\ncheck:\n  command: %s\n  args:\n", strconv.Quote(checkDetection.Command))
		if len(checkDetection.Args) == 0 {
			out.WriteString("    []\n")
		} else {
			for _, arg := range checkDetection.Args {
				fmt.Fprintf(&out, "    - %s\n", strconv.Quote(arg))
			}
		}
	}
	return out.String(), nil
}

func supportedLangs() string {
	langs := make([]string, len(scaffold.SupportedLangs))
	for i, l := range scaffold.SupportedLangs {
		langs[i] = string(l)
	}
	return strings.Join(langs, ", ")
}

func promptInitLanguage(reader *bufio.Reader, out io.Writer) (scaffold.Lang, error) {
	fmt.Fprintln(out, ui.StyleTitle.Render("Create a project"))
	fmt.Fprintln(out, "Choose a language:")
	for i, lang := range scaffold.SupportedLangs {
		fmt.Fprintf(out, "  %s %s\n", ui.StyleStep.Render(fmt.Sprintf("%d.", i+1)), lang)
	}

	for {
		fmt.Fprint(out, ui.StyleBold.Render("Language [1]: "))
		choice, err := readPromptLine(reader)
		if err != nil {
			return "", fmt.Errorf("reading language selection: %w", err)
		}
		if choice == "" {
			choice = "1"
		}
		if index, err := strconv.Atoi(choice); err == nil && index >= 1 && index <= len(scaffold.SupportedLangs) {
			return scaffold.SupportedLangs[index-1], nil
		}
		for _, lang := range scaffold.SupportedLangs {
			if strings.EqualFold(choice, string(lang)) {
				return lang, nil
			}
		}
		fmt.Fprintln(out, ui.StyleWarn.Render("Choose a listed number or language name."))
	}
}

func promptProjectName(reader *bufio.Reader, out io.Writer, fallback string) (string, error) {
	fmt.Fprintf(out, "%s ", ui.StyleBold.Render("Project name ["+fallback+"]:"))
	name, err := readPromptLine(reader)
	if err != nil {
		return "", fmt.Errorf("reading project name: %w", err)
	}
	if name == "" {
		return fallback, nil
	}
	return name, nil
}

func readPromptLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	if err == io.EOF && line == "" {
		return "", io.EOF
	}
	return strings.TrimSpace(line), nil
}
