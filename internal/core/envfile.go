package core

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var simpleEnvLinePattern = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)

func ReadSimpleEnvFile(envFile string) (map[string]string, error) {
	file, err := os.Open(envFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	defer file.Close()

	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		matches := simpleEnvLinePattern.FindStringSubmatch(scanner.Text())
		if matches == nil {
			continue
		}
		values[matches[1]] = matches[2]
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return values, nil
}

func WriteSimpleEnvFile(envFile string, values map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(envFile), 0o700); err != nil {
		return err
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	tmpFile, err := os.CreateTemp(filepath.Dir(envFile), ".envfile-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	if err := tmpFile.Chmod(0o600); err != nil {
		return err
	}

	var builder strings.Builder
	for _, key := range keys {
		builder.WriteString(key)
		builder.WriteByte('=')
		builder.WriteString(values[key])
		builder.WriteByte('\n')
	}

	if _, err := tmpFile.WriteString(builder.String()); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, envFile); err != nil {
		return err
	}

	return nil
}
