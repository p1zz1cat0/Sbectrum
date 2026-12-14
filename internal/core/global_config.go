package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// SBECTRUM_HOME permits isolated automation; normally this is ~/.sbectrum.
func globalConfigDir() (string, error) {
	if dir := os.Getenv("SBECTRUM_HOME"); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", errors.New("SBECTRUM_HOME must be an absolute path")
		}
		return filepath.Clean(dir), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, DotDir), nil
}

func ensureGlobalConfigDir() (string, error) {
	dir, err := globalConfigDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("global config directory must be a real directory")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return "", err
	}
	// Also protect the local dotenv file when HOME happens to be a Git repo.
	ignore := filepath.Join(dir, ".gitignore")
	data, err := os.ReadFile(ignore)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	before := string(data)
	for _, line := range []string{".env", ".env.lock"} {
		if !containsIgnoreLine(string(data), line) {
			if len(data) > 0 && data[len(data)-1] != '\n' {
				data = append(data, '\n')
			}
			data = append(data, []byte(line+"\n")...)
		}
	}
	if string(data) != before {
		if err := writeAtomic(ignore, data); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func containsIgnoreLine(body, line string) bool {
	for _, item := range splitEnvLines(body) {
		if item == line {
			return true
		}
	}
	return false
}

// legacyNotes reports the user-level legacy_notes switch. It lets confirm
// keep a file doc in the old overview/notes sentinel format during the
// migration to one free-text body. It lives in the user config, not the
// repository config, so it never enters a commit.
func legacyNotes() (bool, error) {
	dir, err := globalConfigDir()
	if err != nil {
		return false, err
	}
	full := filepath.Join(dir, configName)
	path := full
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, full); err == nil && filepath.IsLocal(rel) {
			path = "~/" + filepath.ToSlash(rel)
		}
	}
	raw, err := readConfigFile(full)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("invalid %s: %w", path, err)
	}
	value, ok := raw["legacy_notes"]
	if !ok {
		return false, nil
	}
	enabled, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("invalid %s: legacy_notes must be a boolean", path)
	}
	return enabled, nil
}

func readGlobalConfigMap() (map[string]any, error) {
	dir, err := globalConfigDir()
	if err != nil {
		return nil, err
	}
	values, err := readConfigFile(filepath.Join(dir, configName))
	if os.IsNotExist(err) {
		return map[string]any{}, nil
	}
	return values, err
}

func writeGlobalConfigMap(raw map[string]any) error {
	dir, err := ensureGlobalConfigDir()
	if err != nil {
		return err
	}
	return writeConfigFile(filepath.Join(dir, configName), raw)
}
