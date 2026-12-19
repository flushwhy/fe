// Package doctor checks that required tools are installed and configs are sane.
package doctor

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/flushwhy/fe/internal/ui"
)

type Result struct {
	Name    string
	OK      bool
	Message string
	Fix     string
}

func Run() []Result {
	cwd, err := os.Getwd()
	if err != nil {
		return []Result{{Name: "working directory", OK: false, Message: err.Error()}}
	}

	var results []Result

	_ = ui.RunSpinner("Detecting project type", func() error {
		time.Sleep(150 * time.Millisecond) // let spinner render
		return nil
	})

	lang := detectLang(cwd)
	results = append(results, Result{
		Name:    "project type",
		OK:      lang != "",
		Message: describeLang(lang, cwd),
	})

	_ = ui.RunSpinner("Checking common tools", func() error {
		time.Sleep(100 * time.Millisecond)
		return nil
	})

	results = append(results, checkBinary("git", ""))
	results = append(results, checkBinary("make", "brew install make  /  apt install make"))

	switch lang {
	case "c", "cpp":
		_ = ui.RunSpinner("Checking C/C++ toolchain", func() error {
			time.Sleep(100 * time.Millisecond)
			return nil
		})
		results = append(results, checkBinary("clangd", "brew install llvm  /  apt install clangd"))
		results = append(results, checkBinary("bear", "brew install bear  /  apt install bear"))
		results = append(results, checkClangdConfig(cwd))
		results = append(results, checkCompileCommands(cwd))
		if lang == "cpp" {
			results = append(results, checkBinary("cmake", "brew install cmake  /  apt install cmake"))
			results = append(results, checkCMakeExportFlag(cwd))
		}
	case "odin":
		_ = ui.RunSpinner("Checking Odin toolchain", func() error {
			time.Sleep(100 * time.Millisecond)
			return nil
		})
		results = append(results, checkBinary("odin", "https://odin-lang.org/docs/install/"))
		results = append(results, checkBinary("ols", "https://github.com/DanielGavin/ols"))
		results = append(results, checkOLSConfig(cwd))
	case "zig":
		_ = ui.RunSpinner("Checking Zig toolchain", func() error {
			time.Sleep(100 * time.Millisecond)
			return nil
		})
		results = append(results, checkBinary("zig", "https://ziglang.org/download/"))
		results = append(results, checkBinary("zls", "https://github.com/zigtools/zls"))
		results = append(results, checkZLSConfig(cwd))
	case "go":
		_ = ui.RunSpinner("Checking Go toolchain", func() error {
			time.Sleep(100 * time.Millisecond)
			return nil
		})
		results = append(results, checkBinary("go", "https://go.dev/dl/"))
		results = append(results, checkBinary("gopls", "go install golang.org/x/tools/gopls@latest"))
		results = append(results, checkGoMod(cwd))
	}

	return results
}

func Print(results []Result) bool {
	allOK := true
	fmt.Println()

	for _, r := range results {
		if r.OK {
			fmt.Printf("  %s  %-32s %s\n",
				ui.StyleSuccess.Render(ui.IconOK),
				ui.StyleBold.Render(r.Name),
				ui.StyleDim.Render(r.Message),
			)
		} else {
			allOK = false
			fmt.Printf("  %s  %-32s %s\n",
				ui.StyleError.Render(ui.IconFail),
				ui.StyleBold.Render(r.Name),
				ui.StyleError.Render(r.Message),
			)
			if r.Fix != "" {
				fmt.Printf("     %s %s\n",
					ui.StyleDim.Render("fix:"),
					ui.StyleDim.Render(r.Fix),
				)
			}
		}
	}

	fmt.Println()
	if allOK {
		ui.OK("All checks passed")
	} else {
		fails := 0
		for _, r := range results {
			if !r.OK {
				fails++
			}
		}
		ui.Warn("%d check(s) failed — run 'fe add <tool>' to fix most issues", fails)
	}

	return allOK
}

func detectLang(root string) string {
	checks := []struct {
		file string
		lang string
	}{
		{"build.zig", "zig"},
		{"go.mod", "go"},
		{"CMakeLists.txt", "cpp"},
		{"*.cpp", "cpp"},
		{"src/*.cpp", "cpp"},
		{"Makefile", "c"},
		{"*.c", "c"},
		{"src/*.c", "c"},
		{"*.odin", "odin"},
		{"src/*.odin", "odin"},
	}
	for _, c := range checks {
		matches, _ := filepath.Glob(filepath.Join(root, c.file))
		if len(matches) > 0 {
			return c.lang
		}
	}
	return ""
}

func describeLang(lang, root string) string {
	if lang == "" {
		return "unknown — no recognised source files found"
	}
	return fmt.Sprintf("%s project at %s", lang, filepath.Base(root))
}

func checkBinary(name, installHint string) Result {
	path, err := exec.LookPath(name)
	if err != nil {
		fix := installHint
		if fix == "" {
			fix = fmt.Sprintf("install %s and ensure it is in PATH", name)
		}
		return Result{Name: name, OK: false, Message: "not found in PATH", Fix: fix}
	}
	return Result{Name: name, OK: true, Message: path}
}

func checkClangdConfig(root string) Result {
	name := ".clangd config"
	path := filepath.Join(root, ".clangd")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Result{Name: name, OK: false, Message: ".clangd not found", Fix: "run: fe add clangd"}
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return Result{Name: name, OK: false, Message: err.Error()}
	}
	if !strings.Contains(string(content), "CompileFlags") {
		return Result{
			Name:    name,
			OK:      false,
			Message: ".clangd missing CompileFlags section",
			Fix:     "run: fe add clangd  (backs up existing file)",
		}
	}
	return Result{Name: name, OK: true, Message: ".clangd looks good"}
}

func checkCompileCommands(root string) Result {
	name := "compile_commands.json"
	candidates := []string{
		filepath.Join(root, "compile_commands.json"),
		filepath.Join(root, "build", "compile_commands.json"),
		filepath.Join(root, "cmake-build-debug", "compile_commands.json"),
		filepath.Join(root, "cmake-build-release", "compile_commands.json"),
		filepath.Join(root, "out", "build", "compile_commands.json"),
	}
	if settingsData, err := os.ReadFile(filepath.Join(root, ".vscode", "settings.json")); err == nil {
		var settings map[string]json.RawMessage
		var configuredDir string
		if json.Unmarshal(settingsData, &settings) == nil && json.Unmarshal(settings["cmake.buildDirectory"], &configuredDir) == nil && configuredDir != "" {
			buildDir := strings.ReplaceAll(configuredDir, "${workspaceFolder}", root)
			buildDir = strings.ReplaceAll(buildDir, "${workspaceRoot}", root)
			var buildType string
			_ = json.Unmarshal(settings["cmake.buildType"], &buildType)
			if buildType == "" {
				buildType = "Debug"
			}
			buildDir = strings.ReplaceAll(buildDir, "${buildType}", buildType)
			if !filepath.IsAbs(buildDir) {
				buildDir = filepath.Join(root, buildDir)
			}
			candidates = append(candidates, filepath.Join(buildDir, "compile_commands.json"))
		}
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			content, _ := os.ReadFile(path)
			var arr []interface{}
			if err := json.Unmarshal(content, &arr); err != nil {
				return Result{
					Name:    name,
					OK:      false,
					Message: fmt.Sprintf("%s is not valid JSON", path),
					Fix:     "regenerate: bear -- make  or  cmake -B build ...",
				}
			}
			if len(arr) == 0 {
				return Result{
					Name:    name,
					OK:      false,
					Message: fmt.Sprintf("%s is an empty stub — clangd won't index", path),
					Fix:     "run: bear -- make  or  cmake -B build -DCMAKE_EXPORT_COMPILE_COMMANDS=ON",
				}
			}
			return Result{Name: name, OK: true, Message: fmt.Sprintf("%s (%d entries)", path, len(arr))}
		}
	}
	return Result{
		Name:    name,
		OK:      false,
		Message: "not found — clangd will not index your code",
		Fix:     "run: fe add clangd  then  bear -- make  or cmake",
	}
}

func checkCMakeExportFlag(root string) Result {
	name := "CMAKE_EXPORT_COMPILE_COMMANDS"
	content, err := os.ReadFile(filepath.Join(root, "CMakeLists.txt"))
	if err != nil {
		return Result{Name: name, OK: false, Message: "CMakeLists.txt not found"}
	}
	if strings.Contains(string(content), "CMAKE_EXPORT_COMPILE_COMMANDS") {
		return Result{Name: name, OK: true, Message: "set in CMakeLists.txt"}
	}
	if checkCompileCommands(root).OK {
		return Result{Name: name, OK: true, Message: "enabled in the active build configuration"}
	}
	return Result{
		Name:    name,
		OK:      false,
		Message: "not enabled in the active CMake build",
		Fix:     "run: fe fix compile-commands",
	}
}

func checkOLSConfig(root string) Result {
	name := "ols.json"
	path := filepath.Join(root, "ols.json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Result{Name: name, OK: false, Message: "ols.json not found", Fix: "run: fe add ols"}
	}
	content, _ := os.ReadFile(path)
	var cfg map[string]interface{}
	if err := json.Unmarshal(content, &cfg); err != nil {
		return Result{Name: name, OK: false, Message: "ols.json is not valid JSON", Fix: "run: fe add ols"}
	}
	return Result{Name: name, OK: true, Message: "ols.json looks good"}
}

func checkZLSConfig(root string) Result {
	name := "zls.json"
	if _, err := os.Stat(filepath.Join(root, "zls.json")); os.IsNotExist(err) {
		return Result{Name: name, OK: false, Message: "zls.json not found", Fix: "run: fe add zls"}
	}
	return Result{Name: name, OK: true, Message: "zls.json present"}
}

func checkGoMod(root string) Result {
	name := "go.mod"
	if _, err := os.Stat(filepath.Join(root, "go.mod")); os.IsNotExist(err) {
		return Result{Name: name, OK: false, Message: "go.mod not found", Fix: "run: go mod init <module>"}
	}
	return Result{Name: name, OK: true, Message: "go.mod present"}
}

func CheckGeneratedUntracked(root string) Result {
	cmd := exec.Command("git", "-C", root, "status", "--porcelain", "--untracked-files=all")
	out, err := cmd.Output()
	if err != nil {
		return Result{Name: "generated untracked files", OK: true, Message: "git status unavailable"}
	}
	foundBuild, foundDist := false, false
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(line, "?? ") {
			continue
		}
		path := filepath.ToSlash(strings.TrimSpace(strings.TrimPrefix(line, "?? ")))
		if strings.HasPrefix(path, "build/") {
			foundBuild = true
		}
		if strings.HasPrefix(path, "dist/") {
			foundDist = true
		}
	}
	entries := []string{}
	if foundBuild {
		entries = append(entries, "/build/")
	}
	if foundDist {
		entries = append(entries, "/dist/")
	}
	if len(entries) == 0 {
		return Result{Name: "generated untracked files", OK: true, Message: "no untracked build or dist outputs"}
	}
	return Result{Name: "generated untracked files", OK: false, Message: "generated build output is untracked and may block release workflows", Fix: strings.Join(entries, " ")}
}

// ApplyFixes runs only the explicitly supported, non-destructive repair recipes.
// It never installs tools or edits project configuration automatically.
func ApplyFixes(root string, results []Result, dryRun bool) ([]string, error) {
	var messages []string
	for _, result := range results {
		if result.OK {
			continue
		}
		if result.Name == "generated untracked files" {
			entry := strings.TrimSpace(result.Fix)
			if entry != "" && (entry == "/build/" || entry == "/dist/") {
				ignorePath := filepath.Join(root, ".gitignore")
				content, _ := os.ReadFile(ignorePath)
				if strings.Contains(string(content), entry) {
					messages = append(messages, ".gitignore already contains "+entry)
					continue
				}
				if dryRun {
					messages = append(messages, "dry run: append "+entry+" to .gitignore")
					continue
				}
				f, err := os.OpenFile(ignorePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
				if err != nil {
					return messages, err
				}
				if len(content) > 0 && content[len(content)-1] != '\n' {
					_, _ = f.WriteString("\n")
				}
				_, err = f.WriteString(entry + "\n")
				closeErr := f.Close()
				if err != nil {
					return messages, err
				}
				if closeErr != nil {
					return messages, closeErr
				}
				messages = append(messages, "added "+entry+" to .gitignore")
			}
			continue
		}
		if result.Name != "compile_commands.json" {
			if result.Fix != "" {
				messages = append(messages, result.Name+": manual action: "+result.Fix)
			}
			continue
		}
		cmake, err := exec.LookPath("cmake")
		if err != nil {
			messages = append(messages, "compile_commands.json: install CMake or regenerate the database with your build tool")
			continue
		}
		buildDir := filepath.Join(root, "build")
		if _, err := os.Stat(filepath.Join(root, "CMakeLists.txt")); err != nil {
			messages = append(messages, "compile_commands.json: no root CMakeLists.txt; use the project's native build command")
			continue
		}
		args := []string{"-S", root, "-B", buildDir, "-DCMAKE_EXPORT_COMPILE_COMMANDS=ON"}
		if dryRun {
			messages = append(messages, "dry run: "+cmake+" "+strings.Join(args, " "))
			continue
		}
		command := exec.Command(cmake, args...)
		output, err := command.CombinedOutput()
		if err != nil {
			return messages, fmt.Errorf("refresh compile_commands.json: %w: %s", err, strings.TrimSpace(string(output)))
		}
		messages = append(messages, "refreshed "+filepath.Join(buildDir, "compile_commands.json"))
	}
	return messages, nil
}
