package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

const confirmedRel = DotDir + "/confirmed"

func lockConfirmed(root string) (func(), error) {
	file, err := os.Open(filepath.Join(root, DotDir))
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()
		return nil, err
	}
	return func() { syscall.Flock(int(file.Fd()), syscall.LOCK_UN); file.Close() }, nil
}

type confirmations map[string]string

func readConfirmations(root string) (confirmations, error) {
	records := confirmations{}
	data, err := os.ReadFile(filepath.Join(root, confirmedRel))
	if os.IsNotExist(err) {
		return records, nil
	}
	if err != nil {
		return nil, err
	}
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		hash, encoded, ok := strings.Cut(line, " ")
		source, err := strconv.Unquote(encoded)
		if !ok || err != nil || hash == "" || source == "" || records[source] != "" {
			return nil, fmt.Errorf("%s: invalid confirmation on line %d", confirmedRel, i+1)
		}
		records[source] = hash
	}
	return records, nil
}

// save writes the records in source path order.
func (records confirmations) save(root string) error {
	if _, err := appendGitignore(root, []string{confirmedRel}); err != nil {
		return err
	}
	paths := make([]string, 0, len(records))
	for path := range records {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var contents strings.Builder
	for _, path := range paths {
		fmt.Fprintf(&contents, "%s %q\n", records[path], path)
	}
	file := filepath.Join(root, confirmedRel)
	if data, err := os.ReadFile(file); err == nil && string(data) == contents.String() {
		return nil
	}
	return writeAtomicMode(file, []byte(contents.String()), 0600)
}
