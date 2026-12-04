package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sbectrum/internal/storage"
)

const DotDir = ".sbectrum"

// configSchema is the disk contract version of a repository's config.toml. A
// workspace written by a newer sbec announces itself here; refusing to guess
// what its other keys mean is the point of the check.
const configSchema = 1

// checkConfigSchema runs on every read of a repository config. The schema is
// the one field whose meaning cannot be inferred from the file: a newer writer
// may have given its neighbours new meanings, so an unreadable version has to
// stop the read rather than be interpreted and written back.
func checkConfigSchema(values map[string]any) error {
	raw, exists := values["schema"]
	if !exists {
		return fmt.Errorf("invalid config.toml: missing schema; add `schema = %d`", configSchema)
	}
	schema, ok := raw.(int64)
	if !ok {
		return fmt.Errorf("invalid config.toml: schema must be an integer, got %v", raw)
	}
	if schema != int64(configSchema) {
		return fmt.Errorf("invalid config.toml: schema %d is not supported by this sbec, which reads schema %d", schema, configSchema)
	}
	return nil
}

var sourceExtensions = map[string]bool{
	".swift": true, ".c": true, ".h": true, ".cpp": true, ".cc": true,
	".cxx": true, ".hpp": true, ".hh": true, ".m": true, ".mm": true, ".py": true, ".go": true,
}

type Config struct {
	Schema      int      `json:"schema"`
	SourceRoots []string `json:"source_roots"`
	Ignore      []string `json:"ignore"`
}

type File struct {
	Path string
}

// ErrAlreadyInitialized reports that .sbectrum already exists in the target directory.
var ErrAlreadyInitialized = errors.New("already initialized")

func Init(path string) (string, Config, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return "", Config{}, err
	}
	dot := filepath.Join(root, DotDir)
	if _, err := os.Stat(dot); err == nil {
		return "", Config{}, fmt.Errorf("%w: %s/", ErrAlreadyInitialized, DotDir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", Config{}, err
	}
	for _, name := range []string{"docs", "features", "guides", "attachments", "orphans"} {
		if err := os.MkdirAll(filepath.Join(dot, name), 0o755); err != nil {
			return "", Config{}, err
		}
	}
	roots := []string{"."}
	if info, err := os.Stat(filepath.Join(root, "Sources")); err == nil && info.IsDir() {
		roots = []string{"Sources"}
	}
	config := Config{Schema: configSchema, SourceRoots: roots, Ignore: []string{}}
	if err := writeConfigMap(root, map[string]any{"schema": config.Schema, "source_roots": config.SourceRoots, "ignore": config.Ignore}); err != nil {
		return "", Config{}, err
	}
	return root, config, nil
}

func Locate(start string) (string, error) {
	current, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if info, err := os.Stat(filepath.Join(current, DotDir)); err == nil && info.IsDir() {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", errors.New("not a Sbectrum workspace (no .sbectrum/ found); run `sbec init` first")
		}
		current = parent
	}
}

func LoadConfig(root string) (Config, error) {
	raw, err := readConfigMap(root)
	if err != nil {
		return Config{}, err
	}
	var config Config
	if err := decodeConfigValues(raw, &config); err != nil {
		return Config{}, fmt.Errorf("invalid config.toml: %w", err)
	}
	if len(config.SourceRoots) == 0 {
		return Config{}, errors.New("invalid config.toml: source_roots must not be empty")
	}
	for _, sourceRoot := range config.SourceRoots {
		clean := filepath.Clean(filepath.FromSlash(sourceRoot))
		if sourceRoot == "" || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return Config{}, fmt.Errorf("invalid config.toml: source_root must be repository-relative: %s", sourceRoot)
		}
	}
	return config, nil
}

// Scan lists source paths. The caller hashes files when its command needs them.
func Scan(root string, config Config) ([]File, error) {
	cleanRoot := filepath.Clean(root)
	var rootPrefix string
	if cleanRoot == string(filepath.Separator) {
		rootPrefix = cleanRoot
	} else if cleanRoot != "." {
		rootPrefix = cleanRoot + string(filepath.Separator)
	}
	var seen map[string]struct{}
	if len(config.SourceRoots) > 1 {
		seen = map[string]struct{}{}
	}
	var files []File
	for _, sourceRoot := range config.SourceRoots {
		base := filepath.Join(cleanRoot, filepath.FromSlash(sourceRoot))
		info, err := os.Stat(base)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("invalid config.toml: sourceRoot does not exist: %s", sourceRoot)
		}
		err = filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if path == cleanRoot {
				return nil
			}
			var rel string
			if cleanRoot == "." {
				rel = path
			} else if strings.HasPrefix(path, rootPrefix) {
				rel = path[len(rootPrefix):]
			} else {
				var err error
				rel, err = filepath.Rel(cleanRoot, path)
				if err != nil {
					return err
				}
			}
			if filepath.Separator != '/' {
				rel = filepath.ToSlash(rel)
			}
			if rel == "." {
				return nil
			}
			isDir := entry.IsDir()
			if ignored(rel, isDir, config.Ignore) {
				if isDir {
					return filepath.SkipDir
				}
				return nil
			}
			if isDir || entry.Type()&os.ModeSymlink != 0 || !hasSourceExtension(rel) {
				return nil
			}
			if seen != nil {
				if _, dup := seen[rel]; dup {
					return nil
				}
				seen[rel] = struct{}{}
			}
			files = append(files, File{Path: rel})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

func hasSourceExtension(path string) bool {
	ext := filepath.Ext(path)
	if ext == "" {
		return false
	}
	if sourceExtensions[ext] {
		return true
	}
	return sourceExtensions[strings.ToLower(ext)]
}

func ignored(path string, isDir bool, rules []string) bool {
	for rest := path; ; {
		part, after, hasSlash := strings.Cut(rest, "/")
		if strings.HasPrefix(part, ".") || part == "DerivedData" || part == "Pods" || part == "node_modules" {
			return true
		}
		if !hasSlash {
			break
		}
		rest = after
	}
	for _, rule := range rules {
		if strings.ContainsAny(rule, "*?") {
			target := path
			if !strings.Contains(rule, "/") {
				if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
					target = path[slash+1:]
				}
			}
			if ok, _ := filepath.Match(rule, target); ok {
				return true
			}
		} else {
			trimmed := strings.TrimSuffix(rule, "/")
			if path == rule || len(path) > len(trimmed) && path[len(trimmed)] == '/' && strings.HasPrefix(path, trimmed) {
				return true
			}
		}
	}
	return false
}

func HashFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return hashBytes(data), nil
}

func DocPath(root, sourcePath string) string {
	return filepath.Join(root, DotDir, "docs", filepath.FromSlash(sourcePath)+".md")
}

func docExists(root, sourcePath string) bool {
	_, err := os.Stat(DocPath(root, sourcePath))
	return err == nil
}

func ValidateSourcePath(root, path string) error {
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
	if path == "" || filepath.IsAbs(path) || clean != path || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("invalid repository-relative path: %s", path)
	}
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil || info.IsDir() {
		return fmt.Errorf("source file not found: %s", path)
	}
	config, err := LoadConfig(root)
	if err != nil {
		return err
	}
	inSourceRoot := false
	for _, sourceRoot := range config.SourceRoots {
		rootPath := filepath.ToSlash(filepath.Clean(filepath.FromSlash(sourceRoot)))
		if rootPath == "." || path == rootPath || strings.HasPrefix(path, strings.TrimSuffix(rootPath, "/")+"/") {
			inSourceRoot = true
			break
		}
	}
	if !inSourceRoot || ignored(path, false, config.Ignore) || !hasSourceExtension(path) {
		return fmt.Errorf("source file is outside the configured scan: %s", path)
	}
	return nil
}

func writeAtomic(path string, data []byte) error {
	return writeAtomicMode(path, data, 0o644)
}

func writeAtomicMode(path string, data []byte, mode os.FileMode) error {
	return storage.WriteAtomic(path, data, mode)
}
