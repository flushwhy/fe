package inspect

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type cacheEnvelope struct {
	Fingerprint string  `json:"fingerprint"`
	Report      *Report `json:"report"`
}

// InspectCached caches only the deterministic inspection report. Config and lock
// files are fingerprinted so project metadata changes invalidate stale results.
func InspectCached(root string, bypass bool) (*Report, bool, error) {
	if root == "" {
		root = "."
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, false, err
	}
	fingerprint, err := projectFingerprint(abs)
	if err != nil {
		return nil, false, err
	}
	cacheDir := filepath.Join(abs, ".fe", "cache")
	cachePath := filepath.Join(cacheDir, "inspect.json")
	if !bypass {
		if data, e := os.ReadFile(cachePath); e == nil {
			var entry cacheEnvelope
			if json.Unmarshal(data, &entry) == nil && entry.Fingerprint == fingerprint && entry.Report != nil {
				return entry.Report, true, nil
			}
		}
	}
	report, err := Inspect(abs)
	if err != nil {
		return nil, false, err
	}
	if err = os.MkdirAll(cacheDir, 0750); err != nil {
		return report, false, nil
	}
	data, err := json.Marshal(cacheEnvelope{Fingerprint: fingerprint, Report: report})
	if err == nil {
		_ = os.WriteFile(cachePath, data, 0600)
	}
	return report, false, nil
}
func projectFingerprint(root string) (string, error) {
	names := []string{".fe.yaml", ".fe.yml", "fe.yaml", "fe.yml", "go.mod", "go.sum", "Cargo.toml", "Cargo.lock", "package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "pyproject.toml", "poetry.lock", "Pipfile.lock", "requirements.txt", "CMakeLists.txt", "Makefile", "xmake.lua", "project.godot", "blender_manifest.toml"}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		p := filepath.Join(root, name)
		data, err := os.ReadFile(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var _ = strings.TrimSpace
