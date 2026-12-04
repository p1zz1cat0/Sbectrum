package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func splitEnvLines(body string) []string { return strings.Split(body, "\n") }

// Assignment-only dotenv: never execute shell code or expand variables.
func parseEnv(body []byte) (map[string]string, error) {
	values := map[string]string{}
	for i, line := range splitEnvLines(string(body)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || !keyEnvPattern.MatchString(name) {
			return nil, fmt.Errorf("invalid global .env assignment on line %d", i+1)
		}
		if _, exists := values[name]; exists {
			return nil, fmt.Errorf("duplicate global .env variable on line %d", i+1)
		}
		if strings.HasPrefix(value, "\"") || strings.HasPrefix(value, "'") {
			quote, end := value[0], 1
			for end < len(value) && value[end] != quote {
				if quote == '"' && value[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(value) {
				return nil, fmt.Errorf("invalid global .env quoting on line %d", i+1)
			}
			tail := strings.TrimSpace(value[end+1:])
			if tail != "" && !strings.HasPrefix(tail, "#") {
				return nil, fmt.Errorf("invalid global .env quoting on line %d", i+1)
			}
			if quote == '"' {
				decoded, err := strconv.Unquote(value[:end+1])
				if err != nil {
					return nil, fmt.Errorf("invalid global .env quoting on line %d", i+1)
				}
				value = decoded
			} else {
				value = value[1:end]
			}
		} else if index := strings.Index(value, " #"); index >= 0 {
			value = strings.TrimSpace(value[:index])
		}
		if strings.ContainsAny(value, "\r\n\x00") {
			return nil, fmt.Errorf("invalid global .env value on line %d", i+1)
		}
		values[name] = value
	}
	return values, nil
}

func readGlobalEnv(dir string) ([]byte, error) {
	directory, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !directory.IsDir() {
		return nil, errors.New("global dotenv directory must be a real directory, not a symlink")
	}
	path := filepath.Join(dir, ".env")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("global .env must be a regular file, not a symlink")
	}
	if info.Mode().Perm() != 0600 {
		return nil, errors.New("global .env must have permissions 0600; run chmod 600 on it")
	}
	return os.ReadFile(path)
}

func lookupKey(env string) (string, string, error) {
	if value := os.Getenv(env); value != "" {
		return value, "env", nil
	}
	dir, err := globalConfigDir()
	if err != nil {
		return "", "missing", err
	}
	body, err := readGlobalEnv(dir)
	if err != nil {
		return "", "missing", err
	}
	values, err := parseEnv(body)
	if err != nil {
		return "", "missing", err
	}
	if value := values[env]; value != "" {
		return value, "file", nil
	}
	return "", "missing", nil
}

func apiKey(env string) (string, error) {
	value, source, err := lookupKey(env)
	if err != nil {
		return "", err
	}
	if source == "missing" {
		return "", fmt.Errorf("missing API key: export %s or save it with sbec index key", env)
	}
	return value, nil
}

// SetKey reads no repository secrets and returns metadata only. Writers share
// a stable lock file so GUI and CLI cannot lose one another's key updates.
func SetKey(root, which, key string) (KeyStatus, error) {
	config, err := LoadSemantic(root)
	if err != nil {
		return KeyStatus{}, err
	}
	endpoint, err := keyEndpoint(config, which)
	if err != nil {
		return KeyStatus{}, err
	}
	key = strings.TrimSpace(key)
	if len(key) > 65536 || strings.ContainsAny(key, "\r\n\x00") {
		return KeyStatus{}, errors.New("API key must be a single line of at most 64 KiB")
	}
	dir, err := ensureGlobalConfigDir()
	if err != nil {
		return KeyStatus{}, err
	}
	lockPath := filepath.Join(dir, ".env.lock")
	if info, err := os.Lstat(lockPath); err == nil && !info.Mode().IsRegular() {
		return KeyStatus{}, errors.New("global .env lock must be a regular file")
	} else if err != nil && !os.IsNotExist(err) {
		return KeyStatus{}, err
	}
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return KeyStatus{}, err
	}
	defer lock.Close()
	if err := lock.Chmod(0600); err != nil {
		return KeyStatus{}, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return KeyStatus{}, err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	body, err := readGlobalEnv(dir)
	if err != nil {
		return KeyStatus{}, err
	}
	if _, err := parseEnv(body); err != nil {
		return KeyStatus{}, err
	}
	lines := splitEnvLines(string(body))
	output := make([]string, 0, len(lines)+1)
	found := false
	for _, line := range lines {
		name, _, assignment := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if assignment && strings.TrimSpace(name) == endpoint.KeyEnv {
			found = true
			if key != "" {
				output = append(output, endpoint.KeyEnv+"="+strconv.Quote(key))
			}
		} else {
			output = append(output, line)
		}
	}
	if !found && key != "" {
		if len(output) > 0 && output[len(output)-1] == "" {
			output = output[:len(output)-1]
		}
		output = append(output, endpoint.KeyEnv+"="+strconv.Quote(key), "")
	}
	if err := writeAtomicMode(filepath.Join(dir, ".env"), []byte(strings.Join(output, "\n")), 0600); err != nil {
		return KeyStatus{}, err
	}
	_, source, err := lookupKey(endpoint.KeyEnv)
	return KeyStatus{Env: endpoint.KeyEnv, Source: source}, err
}
