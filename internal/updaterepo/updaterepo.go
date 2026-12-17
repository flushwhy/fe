// Package updaterepo builds signed TUF update repositories from build
// artifacts. The output is a static directory of signed metadata and
// hash-prefixed target files that any HTTPS file host can serve and any
// TUF client can verify.
package updaterepo

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

const (
	rootExpiryDays      = 365
	targetsExpiryDays   = 90
	snapshotExpiryDays  = 7
	timestampExpiryDays = 1
	rootExpiryWarnDays  = 30
	stateFileName       = "repo-state.json"
)

// Config describes one signed update repository build.
type Config struct {
	Product      string // required; identifies the application in target metadata
	Channel      string // required; for example "stable"
	Version      string // required; the version being published
	KeysDir      string // required; created by Init
	ArtifactsDir string // required; must contain <os>-<arch> subdirectories
	OutputDir    string // required; written (metadata/ and targets/ subdirectories)
}

// repoState tracks signed metadata versions between publishes. It is a
// publishing convenience, not trust data: the metadata itself is signed.
type repoState struct {
	Root          int64 `json:"root"`
	Targets       int64 `json:"targets"`
	Snapshot      int64 `json:"snapshot"`
	Timestamp     int64 `json:"timestamp"`
	RootExpiresAt int64 `json:"root_expires_at"`
}

type targetCustom struct {
	Product      string `json:"product"`
	Channel      string `json:"channel"`
	Version      string `json:"version"`
	Platform     string `json:"platform"`
	Architecture string `json:"architecture"`
}

// PlannedTarget is one artifact that a publish would sign and copy.
type PlannedTarget struct {
	SourcePath   string
	TargetPath   string
	Platform     string
	Architecture string
	Length       int64
}

// Result reports what a publish wrote.
type Result struct {
	Targets      int
	Versions     map[string]int64
	OutputDir    string
	RootExpiring string // warning shown when root metadata expires soon
}

var roleKeyFiles = map[string]string{
	"root":      "root.pem",
	"targets":   "targets.pem",
	"snapshot":  "snapshot.pem",
	"timestamp": "timestamp.pem",
}

// Init creates the four ed25519 signing keys and the publish state file.
// The root key authorizes every other role and cannot be recovered if lost.
func Init(keysDir string) error {
	if state, err := loadState(keysDir); err == nil && state != nil {
		return fmt.Errorf("keys already exist in %s; delete the directory to reinitialize (this invalidates every deployed trust root)", keysDir)
	}
	if err := os.MkdirAll(keysDir, 0700); err != nil {
		return fmt.Errorf("create keys directory: %w", err)
	}
	for _, role := range []string{"root", "targets", "snapshot", "timestamp"} {
		if err := writeRoleKey(keysDir, role); err != nil {
			return err
		}
	}
	return saveState(keysDir, &repoState{})
}

// Publish signs the artifacts into a TUF repository at OutputDir.
// With dryRun it only validates the inputs and returns the plan.
func Publish(cfg Config, dryRun bool) (Result, error) {
	if strings.TrimSpace(cfg.Product) == "" || strings.TrimSpace(cfg.Channel) == "" || strings.TrimSpace(cfg.Version) == "" {
		return Result{}, errors.New("product, channel, and version are required")
	}
	state, err := loadState(cfg.KeysDir)
	if err != nil {
		return Result{}, err
	}
	if state == nil {
		return Result{}, fmt.Errorf("no signing keys in %s; run fe repo init first", cfg.KeysDir)
	}

	targets, err := planTargets(cfg)
	if err != nil {
		return Result{}, err
	}
	if len(targets) == 0 {
		return Result{}, fmt.Errorf("no build artifacts found in %s; expected <os>-<arch> subdirectories (for example windows-x64)", cfg.ArtifactsDir)
	}
	result := Result{Targets: len(targets), OutputDir: cfg.OutputDir}
	if dryRun {
		return result, nil
	}

	signers, err := loadSigners(cfg.KeysDir)
	if err != nil {
		return Result{}, err
	}

	targetsVersion := state.Targets + 1
	targetsMeta := metadata.Targets(expireIn(targetsExpiryDays))
	targetsMeta.Signed.Version = targetsVersion
	for _, t := range targets {
		info, err := metadata.TargetFile().FromFile(t.SourcePath, "sha256")
		if err != nil {
			return Result{}, fmt.Errorf("hash %q: %w", t.SourcePath, err)
		}
		payload, err := json.Marshal(targetCustom{
			Product:      cfg.Product,
			Channel:      cfg.Channel,
			Version:      cfg.Version,
			Platform:     t.Platform,
			Architecture: t.Architecture,
		})
		if err != nil {
			return Result{}, fmt.Errorf("encode custom metadata: %w", err)
		}
		info.Custom = (*json.RawMessage)(&payload)
		targetsMeta.Signed.Targets[t.TargetPath] = info
	}

	snapshotVersion := state.Snapshot + 1
	snapshotMeta := metadata.Snapshot(expireIn(snapshotExpiryDays))
	snapshotMeta.Signed.Version = snapshotVersion
	snapshotMeta.Signed.Meta["targets.json"] = metadata.MetaFile(targetsVersion)

	timestampVersion := state.Timestamp + 1
	timestampMeta := metadata.Timestamp(expireIn(timestampExpiryDays))
	timestampMeta.Signed.Version = timestampVersion
	timestampMeta.Signed.Meta["snapshot.json"] = metadata.MetaFile(snapshotVersion)

	if err := sign(targetsMeta, signers["targets"]); err != nil {
		return Result{}, fmt.Errorf("sign targets metadata: %w", err)
	}
	if err := sign(snapshotMeta, signers["snapshot"]); err != nil {
		return Result{}, fmt.Errorf("sign snapshot metadata: %w", err)
	}
	if err := sign(timestampMeta, signers["timestamp"]); err != nil {
		return Result{}, fmt.Errorf("sign timestamp metadata: %w", err)
	}

	metadataDir := filepath.Join(cfg.OutputDir, "metadata")
	targetsDir := filepath.Join(cfg.OutputDir, "targets")
	if err := os.MkdirAll(metadataDir, 0755); err != nil {
		return Result{}, fmt.Errorf("create metadata directory: %w", err)
	}
	if err := writeVersionedMetadata(metadataDir, "targets", targetsVersion, targetsMeta); err != nil {
		return Result{}, err
	}
	if err := writeVersionedMetadata(metadataDir, "snapshot", snapshotVersion, snapshotMeta); err != nil {
		return Result{}, err
	}
	if err := writeToFile(metadataDir, "timestamp.json", timestampMeta); err != nil {
		return Result{}, err
	}

	if state.Root == 0 {
		rootMeta, rootExpiresAt, err := createRoot(signers)
		if err != nil {
			return Result{}, err
		}
		if err := writeVersionedMetadata(metadataDir, "root", rootMeta.Signed.Version, rootMeta); err != nil {
			return Result{}, err
		}
		state.Root = rootMeta.Signed.Version
		state.RootExpiresAt = rootExpiresAt
	} else {
		result.RootExpiring = rootExpiryWarning(state)
	}

	for _, t := range targets {
		if err := copyHashedTarget(targetsDir, t); err != nil {
			return Result{}, err
		}
	}

	state.Targets = targetsVersion
	state.Snapshot = snapshotVersion
	state.Timestamp = timestampVersion
	if err := saveState(cfg.KeysDir, state); err != nil {
		return Result{}, err
	}

	result.Versions = map[string]int64{
		"root": state.Root, "targets": targetsVersion, "snapshot": snapshotVersion, "timestamp": timestampVersion,
	}
	return result, nil
}

// planTargets walks the artifacts directory and maps every file in an
// <os>-<arch> subdirectory to a TUF target path.
func planTargets(cfg Config) ([]PlannedTarget, error) {
	entries, err := os.ReadDir(cfg.ArtifactsDir)
	if err != nil {
		return nil, fmt.Errorf("read artifacts directory: %w", err)
	}
	var plans []PlannedTarget
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		platform, arch, err := splitPlatform(entry.Name())
		if err != nil {
			return nil, err
		}
		dir := filepath.Join(cfg.ArtifactsDir, entry.Name())
		err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || strings.HasPrefix(d.Name(), ".") {
				return nil
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			plans = append(plans, PlannedTarget{
				SourcePath:   path,
				TargetPath:   filepath.ToSlash(filepath.Join(platform, arch, filepath.FromSlash(rel))),
				Platform:     platform,
				Architecture: arch,
				Length:       info.Size(),
			})
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("read artifacts in %s: %w", dir, err)
		}
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].TargetPath < plans[j].TargetPath })
	return plans, nil
}

// splitPlatform maps fe's <os>-<arch> build directory convention to TUF
// platform and architecture metadata values.
func splitPlatform(dir string) (string, string, error) {
	name := strings.ToLower(dir)
	osName, arch, found := strings.Cut(name, "-")
	if !found || osName == "" || arch == "" {
		return "", "", fmt.Errorf("platform directory %q must use the <os>-<arch> convention (for example windows-x64)", dir)
	}
	if osName == "macos" {
		osName = "darwin"
	}
	if arch == "x64" {
		arch = "amd64"
	}
	return osName, arch, nil
}

func createRoot(signers map[string]signature.Signer) (*metadata.Metadata[metadata.RootType], int64, error) {
	root := metadata.Root(expireIn(rootExpiryDays))
	root.Signed.Version = 1
	expires := root.Signed.Expires
	for _, role := range []string{"root", "targets", "snapshot", "timestamp"} {
		signer := signers[role]
		public, err := signer.PublicKey()
		if err != nil {
			return nil, 0, fmt.Errorf("read %s public key: %w", role, err)
		}
		key, err := metadata.KeyFromPublicKey(public)
		if err != nil {
			return nil, 0, fmt.Errorf("convert %s public key: %w", role, err)
		}
		if err := root.Signed.AddKey(key, role); err != nil {
			return nil, 0, fmt.Errorf("add %s key to root: %w", role, err)
		}
	}
	if err := sign(root, signers["root"]); err != nil {
		return nil, 0, fmt.Errorf("sign root metadata: %w", err)
	}
	return root, expires.Unix(), nil
}

func sign[T metadata.Roles](meta *metadata.Metadata[T], signer signature.Signer) error {
	_, err := meta.Sign(signer)
	return err
}

func rootExpiryWarning(state *repoState) string {
	remaining := time.Until(time.Unix(state.RootExpiresAt, 0))
	if remaining > rootExpiryWarnDays*24*time.Hour {
		return ""
	}
	return fmt.Sprintf("root metadata expires in %d days; rotate the root key and publish a new root before then", int(remaining.Hours()/24)+1)
}

func expireIn(days int) time.Time {
	return time.Now().AddDate(0, 0, days).UTC().Truncate(time.Second)
}

func writeVersionedMetadata(dir, role string, version int64, meta anySigned) error {
	return writeToFile(dir, fmt.Sprintf("%d.%s.json", version, role), meta)
}

type anySigned interface {
	ToBytes(pretty bool) ([]byte, error)
}

func writeToFile(dir, name string, meta anySigned) error {
	data, err := meta.ToBytes(true)
	if err != nil {
		return fmt.Errorf("serialize %s: %w", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

func copyHashedTarget(targetsDir string, t PlannedTarget) error {
	data, err := os.ReadFile(t.SourcePath)
	if err != nil {
		return fmt.Errorf("read %q: %w", t.SourcePath, err)
	}
	digest := sha256Hex(data)
	prefix := strings.LastIndexByte(t.TargetPath, '/')
	dest := t.TargetPath
	if prefix >= 0 {
		dest = t.TargetPath[:prefix+1] + digest + "." + t.TargetPath[prefix+1:]
	} else {
		dest = digest + "." + t.TargetPath
	}
	full := filepath.Join(targetsDir, filepath.FromSlash(dest))
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		return fmt.Errorf("create target directory: %w", err)
	}
	if err := os.WriteFile(full, data, 0644); err != nil {
		return fmt.Errorf("write target file: %w", err)
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := crypto.SHA256.New()
	sum.Write(data)
	return hex.EncodeToString(sum.Sum(nil))
}

func writeRoleKey(keysDir, role string) error {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate %s key: %w", role, err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return fmt.Errorf("marshal %s key: %w", role, err)
	}
	pemData := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	return os.WriteFile(filepath.Join(keysDir, roleKeyFiles[role]), pemData, 0600)
}

func loadSigners(keysDir string) (map[string]signature.Signer, error) {
	signers := make(map[string]signature.Signer, len(roleKeyFiles))
	for role, file := range roleKeyFiles {
		data, err := os.ReadFile(filepath.Join(keysDir, file))
		if err != nil {
			return nil, fmt.Errorf("read %s key: %w", role, err)
		}
		block, _ := pem.Decode(data)
		if block == nil {
			return nil, fmt.Errorf("parse %s key: invalid PEM", role)
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse %s key: %w", role, err)
		}
		private, ok := parsed.(ed25519.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("parse %s key: expected ed25519 private key", role)
		}
		signer, err := signature.LoadSigner(private, crypto.Hash(0))
		if err != nil {
			return nil, fmt.Errorf("load %s signer: %w", role, err)
		}
		signers[role] = signer
	}
	return signers, nil
}

func loadState(keysDir string) (*repoState, error) {
	data, err := os.ReadFile(filepath.Join(keysDir, stateFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read repository state: %w", err)
	}
	var state repoState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("parse repository state in %s: %w", keysDir, err)
	}
	return &state, nil
}

func saveState(keysDir string, state *repoState) error {
	if err := os.MkdirAll(keysDir, 0700); err != nil {
		return fmt.Errorf("create keys directory: %w", err)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode repository state: %w", err)
	}
	if err := os.WriteFile(filepath.Join(keysDir, stateFileName), data, 0600); err != nil {
		return fmt.Errorf("write repository state: %w", err)
	}
	return nil
}
