package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/flushwhy/fe/internal/build"
	"github.com/flushwhy/fe/internal/config"
	"github.com/fsnotify/fsnotify"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Watch a workspace and automate its development loop.",
	Long: `Detects an O3DE project or Gem from its manifests and watches source files.
Source changes trigger an incremental CMake build when configured. Lua and asset changes are
reported for O3DE's existing Asset Processor/reload pipeline; Fe does not
restart the editor or claim to hot-reload native C++ modules.

Run from a project or Gem directory:
  fe watch
  fe watch --build-dir build/linux
  fe watch --target MyGem --target MyGem.Editor
  fe watch --ignore-dir Assets generated cache`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 && !cmd.Flags().Changed("ignore-dir") {
			return fmt.Errorf("extra directory names require --ignore-dir")
		}
		return nil
	},
	RunE: runWatch,
}

func init() {
	rootCmd.AddCommand(watchCmd)
	watchCmd.Flags().String("path", ".", "workspace directory to detect and watch")
	watchCmd.Flags().String("build-dir", "", "configured CMake build directory (auto-detected when possible)")
	watchCmd.Flags().StringArray("target", nil, "CMake target to build for C++ changes (repeatable)")
	watchCmd.Flags().Duration("debounce", 500*time.Millisecond, "quiet period after file changes before rebuilding")
	watchCmd.Flags().StringArray("ignore-dir", nil, "additional directory name to ignore (repeatable)")
}

func runWatch(cmd *cobra.Command, args []string) error {
	path, _ := cmd.Flags().GetString("path")
	root, kind, err := detectWatchWorkspace(path)
	if err != nil {
		return err
	}
	var feConfig *config.Config
	if kind == "Fe project" {
		feConfig, err = loadWatchProjectConfig(root)
		if err != nil {
			return err
		}
	}
	buildDir, _ := cmd.Flags().GetString("build-dir")
	if buildDir != "" {
		if !filepath.IsAbs(buildDir) {
			buildDir = filepath.Join(root, buildDir)
		}
	} else {
		buildDir = findWatchBuildDir(root)
	}
	if kind != "Fe project" && buildDir != "" {
		if _, err := os.Stat(filepath.Join(buildDir, "CMakeCache.txt")); err != nil {
			return fmt.Errorf("build directory %q is not a configured CMake build (CMakeCache.txt missing); pass --build-dir", buildDir)
		}
	}
	targets, _ := cmd.Flags().GetStringArray("target")
	ignoreDirs, _ := cmd.Flags().GetStringArray("ignore-dir")
	ignoreDirs = append(ignoreDirs, args...)
	if feConfig != nil && feConfig.Build.OutputDir != "" {
		outputDir := feConfig.Build.OutputDir
		if !filepath.IsAbs(outputDir) {
			outputDir = filepath.Join(root, outputDir)
		}
		if rel, relErr := filepath.Rel(root, filepath.Clean(outputDir)); relErr == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			ignoreDirs = append(ignoreDirs, rel)
		}
	}
	debounce, _ := cmd.Flags().GetDuration("debounce")
	if debounce < 0 {
		return fmt.Errorf("--debounce cannot be negative")
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("create file watcher: %w", err)
	}
	defer watcher.Close()
	if err := addWatchTreeWithIgnores(watcher, root, ignoreDirs); err != nil {
		return err
	}

	fmt.Printf("Watching %s workspace: %s\n", kind, root)
	if feConfig != nil {
		fmt.Printf("Fe build targets: %d\n", len(feConfig.Build.Targets))
		fmt.Println("Watching declared build inputs; .git, .fe/cache, and build.output_dir are ignored.")
	} else if buildDir != "" {
		fmt.Printf("C++ build directory: %s\n", buildDir)
	} else {
		fmt.Println("No configured CMake build found; source changes will be reported but not built. Pass --build-dir to enable builds.")
	}
	fmt.Println("Press Ctrl-C to stop.")
	var pending []string
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	var timerC <-chan time.Time
	building := false

	for {
		select {
		case <-cmd.Context().Done():
			return nil
		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			if event.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Rename|fsnotify.Remove) == 0 {
				continue
			}
			if watchPathIgnored(root, event.Name, ignoreDirs) {
				continue
			}
			if info, statErr := os.Lstat(event.Name); statErr == nil && event.Op&fsnotify.Create != 0 {
				resolved, resolveErr := filepath.EvalSymlinks(event.Name)
				if resolveErr != nil {
					continue
				}
				if rel, relErr := filepath.Rel(root, resolved); relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					continue
				}
				resolvedInfo, resolvedErr := os.Stat(resolved)
				if resolvedErr == nil && resolvedInfo.IsDir() && (info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
					if watchPathIgnored(root, resolved, ignoreDirs) {
						continue
					}
					if err := addWatchTreeWithIgnores(watcher, resolved, ignoreDirs); err != nil {
						fmt.Fprintf(os.Stderr, "watch directory: %v\n", err)
					}
					continue
				}
			}
			category := classifyWatchFile(event.Name)
			if feConfig != nil {
				if !matchesDeclaredBuildInput(root, event.Name, feConfig.Build.Targets) {
					continue
				}
			} else if category == "" {
				continue
			}
			pending = append(pending, event.Name)
			if timer == nil {
				timer = time.NewTimer(debounce)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(debounce)
			}
			timerC = timer.C
		case err, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			fmt.Fprintf(os.Stderr, "watcher: %v\n", err)
		case <-timerC:
			timerC = nil
			changed := uniqueStrings(pending)
			pending = nil
			if feConfig != nil {
				for _, file := range changed {
					fmt.Printf("Changed build input: %s\n", file)
				}
				if len(feConfig.Build.Targets) == 0 {
					fmt.Println("No build.targets configured; changes were detected but no build was run.")
					continue
				}
				wdErr := runWatchProjectBuild(root, feConfig.Build, build.DefaultRunner)
				if wdErr != nil {
					fmt.Fprintf(os.Stderr, "Build failed: %v\n", wdErr)
				}
				// Drop generated-output notifications produced by this build while
				// preserving source events that arrived during the build.
				for draining := true; draining; {
					select {
					case queued := <-watcher.Events:
						if !watchPathIgnored(root, queued.Name, ignoreDirs) {
							pending = append(pending, queued.Name)
						}
					default:
						draining = false
					}
				}
				if len(pending) > 0 {
					timer.Reset(debounce)
					timerC = timer.C
				}
				continue
			}
			hasCPP, hasLua, hasAsset := false, false, false
			for _, file := range changed {
				switch classifyWatchFile(file) {
				case "cpp":
					hasCPP = true
				case "lua":
					hasLua = true
				case "asset":
					hasAsset = true
				}
				fmt.Printf("Changed: %s\n", file)
			}
			if hasLua {
				fmt.Println("Lua changed: O3DE's running Asset Processor/runtime pipeline may pick this up; Fe does not restart the editor.")
			}
			if hasAsset {
				fmt.Println("Asset changed: O3DE's Asset Processor handles asset processing and supported live reload.")
			}
			if hasCPP {
				if buildDir == "" {
					fmt.Println("Source changed; configure a CMake build and pass --build-dir to enable automatic builds.")
				} else if !building {
					building = true
					if err := runWatchBuild(cmd.Context(), buildDir, targets); err != nil {
						fmt.Fprintf(os.Stderr, "Build failed: %v\n", err)
					} else {
						fmt.Println("Build succeeded. Native C++ changes may still require an editor or game restart to load.")
					}
					building = false
				}
			}
		}
	}
}

func loadWatchProjectConfig(root string) (*config.Config, error) {
	for _, name := range []string{".fe.yaml", ".fe.yml", "fe.yaml"} {
		file := filepath.Join(root, name)
		if _, err := os.Stat(file); err == nil {
			viper.SetConfigFile(file)
			if err := viper.ReadInConfig(); err != nil {
				return nil, fmt.Errorf("read project config %q: %w", file, err)
			}
			return loadProjectConfig()
		}
	}
	return nil, fmt.Errorf("no Fe config found in workspace %q", root)
}

func watchPathIgnored(root, candidate string, extraIgnored []string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return true
	}
	rel = filepath.Clean(rel)
	if rel == "." {
		return false
	}
	if ignoredWatchDir(filepath.Base(rel)) {
		return true
	}
	for _, ignored := range extraIgnored {
		ignore := filepath.Clean(filepath.FromSlash(strings.TrimSpace(ignored)))
		if ignore == "." || ignore == "" {
			continue
		}
		if strings.EqualFold(rel, ignore) || strings.HasPrefix(strings.ToLower(rel), strings.ToLower(ignore)+string(filepath.Separator)) {
			return true
		}
		// Bare --ignore-dir values are directory names; configured output paths
		// contain separators and are matched only as root-relative paths above.
		if !strings.ContainsAny(ignore, "/\\") && strings.EqualFold(filepath.Base(rel), ignore) {
			return true
		}
	}
	return false
}

func detectWatchWorkspace(path string) (string, string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", fmt.Errorf("resolve workspace: %w", err)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(abs); resolveErr == nil {
		abs = resolved
	} else if !os.IsNotExist(resolveErr) {
		return "", "", fmt.Errorf("resolve workspace symlinks: %w", resolveErr)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", "", fmt.Errorf("inspect workspace %q: %w", abs, err)
	}
	if !info.IsDir() {
		abs = filepath.Dir(abs)
	}
	for dir := abs; ; dir = filepath.Dir(dir) {
		if fileExists(filepath.Join(dir, ".fe.yaml")) || fileExists(filepath.Join(dir, ".fe.yml")) || fileExists(filepath.Join(dir, "fe.yaml")) {
			return dir, "Fe project", nil
		}
		if fileExists(filepath.Join(dir, "project.json")) {
			return dir, "O3DE project", nil
		}
		if fileExists(filepath.Join(dir, "gem.json")) {
			return dir, "O3DE Gem", nil
		}
		if fileExists(filepath.Join(dir, "engine.json")) {
			return dir, "O3DE engine", nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return "", "", fmt.Errorf("could not detect an O3DE project, Gem, or engine from %q (expected project.json, gem.json, or engine.json in this directory or a parent)", abs)
}

func findWatchBuildDir(root string) string {
	candidates := []string{
		filepath.Join(root, "build"),
		filepath.Join(root, "build", "windows"),
		filepath.Join(root, "build", "linux"),
		filepath.Join(root, "build", "mac"),
		filepath.Join(root, "build", "macos"),
	}
	for _, candidate := range candidates {
		if fileExists(filepath.Join(candidate, "CMakeCache.txt")) {
			return candidate
		}
	}
	return ""
}

func addWatchTree(watcher *fsnotify.Watcher, root string) error {
	return addWatchTreeWithIgnores(watcher, root, nil)
}

func addWatchTreeWithIgnores(watcher *fsnotify.Watcher, root string, extraIgnored []string) error {
	ignored := make(map[string]bool, len(extraIgnored))
	for _, name := range extraIgnored {
		name = strings.TrimSpace(name)
		if name != "" {
			ignored[strings.ToLower(name)] = true
		}
	}
	rootAbs, _ := filepath.Abs(root)
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if entry.IsDir() && path != root && (watchPathIgnored(rootAbs, path, extraIgnored) || watchDirIgnored(entry.Name(), extraIgnored) || ignored[strings.ToLower(entry.Name())]) {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			if err := watcher.Add(path); err != nil {
				return fmt.Errorf("watch %q: %w", path, err)
			}
		}
		return nil
	})
}

func watchDirIgnored(name string, extraIgnored []string) bool {
	if ignoredWatchDir(name) {
		return true
	}
	for _, ignored := range extraIgnored {
		if strings.EqualFold(strings.TrimSpace(ignored), name) {
			return true
		}
	}
	return false
}

func ignoredWatchDir(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".fe", "build", "cache", "user", "bin", "node_modules", "thirdparty", "3rdparty":
		return true
	default:
		return strings.HasPrefix(name, ".")
	}
}

func classifyWatchFile(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cpp", ".cc", ".cxx", ".c", ".h", ".hh", ".hpp", ".hxx", ".inl", ".cmake":
		return "cpp"
	case ".lua":
		return "lua"
	case ".azasset", ".assetinfo", ".prefab", ".slice", ".material", ".mtl", ".shader", ".shaderoption", ".png", ".jpg", ".jpeg", ".tif", ".tiff", ".bmp", ".dds", ".fbx", ".obj", ".gltf", ".glb", ".wav", ".ogg":
		return "asset"
	default:
		if strings.EqualFold(filepath.Base(path), "CMakeLists.txt") {
			return "cpp"
		}
		return ""
	}
}

func runWatchBuild(ctx context.Context, buildDir string, targets []string) error {
	args := []string{"--build", buildDir, "--parallel"}
	if len(targets) > 0 {
		args = append(args, "--target")
		args = append(args, targets...)
	}
	fmt.Printf("Building: cmake %s\n", strings.Join(args, " "))
	build := exec.CommandContext(ctx, "cmake", args...)
	build.Stdout = os.Stdout
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("cmake --build: %w", err)
	}
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func matchesDeclaredBuildInput(root, changed string, targets []config.BuildTarget) bool {
	if len(targets) == 0 {
		return true
	}
	changedAbs, err := filepath.Abs(changed)
	if err != nil {
		return false
	}
	for _, target := range targets {
		for _, input := range target.Inputs {
			path := input
			base := root
			if target.Dir != "" {
				base = filepath.Join(base, target.Dir)
			}
			if !filepath.IsAbs(path) {
				path = filepath.Join(base, path)
			}
			inputAbs, err := filepath.Abs(path)
			if err != nil {
				continue
			}
			if changedAbs == inputAbs {
				return true
			}
			if info, err := os.Stat(inputAbs); err == nil && info.IsDir() {
				if rel, e := filepath.Rel(inputAbs, changedAbs); e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					return true
				}
			}
		}
	}
	return false
}

func runWatchProjectBuild(root string, cfg config.BuildConfig, runner build.Runner) error {
	oldWD, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get current directory: %w", err)
	}
	if err := os.Chdir(root); err != nil {
		return fmt.Errorf("change to watch workspace %q: %w", root, err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	return build.Run(cfg, build.Options{}, runner)
}

[executed on device: mac.local (effa804b-2506-43be-be11-e66a5653a621)]