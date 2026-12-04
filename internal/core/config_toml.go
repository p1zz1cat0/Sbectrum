package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	tomledit "github.com/smm-h/go-toml-edit"
)

const configName = "config.toml"

func readConfigMap(root string) (map[string]any, error) {
	values, err := readConfigFile(filepath.Join(root, DotDir, configName))
	if err != nil {
		return nil, err
	}
	// The repository config is the only document with a schema; the global one
	// shares readConfigFile but is read through readGlobalConfigMap.
	if err := checkConfigSchema(values); err != nil {
		return nil, err
	}
	return values, nil
}

func readConfigFile(path string) (map[string]any, error) {
	doc, err := tomledit.ParseFile(path)
	if err != nil {
		return nil, err
	}
	values, err := tomledit.Decode[map[string]any](doc)
	if err != nil {
		return nil, err
	}
	return *values, nil
}

// Decode only fields owned by the target struct. Unknown TOML values must not
// travel through JSON (e.g. future settings may contain dates or inf).
func decodeConfigValues(value any, target any) error {
	data, err := json.Marshal(configFields(value, reflect.TypeOf(target).Elem()))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func configFields(value any, schema reflect.Type) any {
	values, ok := value.(map[string]any)
	if !ok {
		return value
	}
	result := make(map[string]any)
	switch schema.Kind() {
	case reflect.Struct:
		for i := 0; i < schema.NumField(); i++ {
			field := schema.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if field.PkgPath != "" || name == "-" {
				continue
			}
			if field.Anonymous && name == "" {
				for key, item := range configFields(values, field.Type).(map[string]any) {
					result[key] = item
				}
				continue
			}
			if name == "" {
				name = field.Name
			}
			if item, exists := values[name]; exists {
				result[name] = configFields(item, field.Type)
			}
		}
	case reflect.Map:
		for key, item := range values {
			result[key] = configFields(item, schema.Elem())
		}
	default:
		return value
	}
	return result
}

// Config structs keep their JSON tags for the CLI contract. Project their
// values to maps for TOML editing; never re-encode the document itself.
func configValues(value any) (map[string]any, error) {
	if values, ok := value.(map[string]any); ok {
		return configValue(values).(map[string]any), nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var values map[string]any
	if err := decoder.Decode(&values); err != nil {
		return nil, err
	}
	return configValue(values).(map[string]any), nil
}

func configValue(value any) any {
	switch value := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(value))
		for key, item := range value {
			result[key] = configValue(item)
		}
		return result
	case int:
		return int64(value)
	case []string:
		result := make([]any, len(value))
		for i, item := range value {
			result[i] = item
		}
		return result
	case json.Number:
		if integer, err := value.Int64(); err == nil {
			return integer
		}
		number, _ := value.Float64()
		return number
	case []any:
		result := make([]any, len(value))
		for i, item := range value {
			result[i] = configValue(item)
		}
		return result
	default:
		return value
	}
}

// NaN is a valid TOML value but is not equal to itself under DeepEqual.
func equalConfigValue(before, after any) bool {
	if reflect.DeepEqual(before, after) {
		return true
	}
	switch before := before.(type) {
	case float64:
		after, ok := after.(float64)
		return ok && math.IsNaN(before) && math.IsNaN(after)
	case []any:
		after, ok := after.([]any)
		if !ok || len(before) != len(after) {
			return false
		}
		for i, item := range before {
			if !equalConfigValue(item, after[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		after, ok := after.(map[string]any)
		if !ok || len(before) != len(after) {
			return false
		}
		for key, item := range before {
			value, exists := after[key]
			if !exists || !equalConfigValue(item, value) {
				return false
			}
		}
		return true
	}
	return false
}

// Only changed leaves are edited, so comments and unknown tables survive.
// Typed structs use their JSON field names, but raw TOML values retain their
// native types. Never pass the document through a whole-file formatter.
func writeConfigMap(root string, raw map[string]any) error {
	return writeConfigFile(filepath.Join(root, DotDir, configName), raw)
}

func writeConfigFile(path string, raw map[string]any) error {
	doc, err := tomledit.ParseFile(path)
	if errors.Is(err, os.ErrNotExist) {
		doc, err = tomledit.Parse(nil)
	}
	if err != nil {
		return err
	}
	existing, err := tomledit.Decode[map[string]any](doc)
	if err != nil {
		return err
	}
	before, err := configValues(*existing)
	if err != nil {
		return err
	}
	after, err := configValues(raw)
	if err != nil {
		return err
	}
	var patch func([]tomledit.PathSegment, map[string]any, map[string]any) error
	patch = func(prefix []tomledit.PathSegment, before, after map[string]any) error {
		keys := make([]string, 0, len(before)+len(after))
		for key := range before {
			keys = append(keys, key)
		}
		for key := range after {
			if _, exists := before[key]; !exists {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			old, exists := before[key]
			value, present := after[key]
			if exists && present && equalConfigValue(old, value) {
				continue
			}
			segments := append(append([]tomledit.PathSegment{}, prefix...), tomledit.PathSegment{Key: key})
			name := tomledit.JoinPath(segments)
			if !present {
				if err := doc.Delete(name); err != nil {
					return err
				}
				continue
			}
			if table, ok := value.(map[string]any); ok {
				prior, wasTable := old.(map[string]any)
				if !wasTable {
					if exists {
						if err := doc.Delete(name); err != nil {
							return err
						}
					}
					if err := doc.NewTable(name); err != nil {
						return err
					}
				}
				if err := patch(segments, prior, table); err != nil {
					return err
				}
			} else {
				if _, wasTable := old.(map[string]any); wasTable {
					if err := doc.Delete(name); err != nil {
						return err
					}
				}
				if err := doc.SetCreate(name, configValue(value)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := patch(nil, before, after); err != nil {
		return err
	}
	output := doc.Bytes()
	if _, err := tomledit.Parse(output); err != nil {
		return err
	}
	return writeAtomic(path, output)
}
