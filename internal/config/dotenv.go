package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// DotEnvFile is the name of the environment file loaded from the working
// directory at start-up, relative to the server binary's working directory.
const DotEnvFile = ".env"

// LoadDotEnv reads KEY=VALUE pairs from path into the process environment and
// returns how many variables it set. Variables that are already set keep their
// value, matching the dotenv library the TypeScript server used. A missing
// file is not an error: it simply sets nothing.
func LoadDotEnv(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	defer f.Close()
	vars, err := parseDotEnv(f)
	if err != nil {
		return 0, fmt.Errorf("parsing %s: %w", path, err)
	}
	set := 0
	for key, value := range vars {
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return set, err
			}
			set++
		}
	}
	return set, nil
}

// parseDotEnv understands the subset of the dotenv format that matters for
// credential files: blank lines, comments, an optional "export " prefix,
// single- or double-quoted values, and trailing comments on bare values.
func parseDotEnv(r io.Reader) (map[string]string, error) {
	vars := make(map[string]string)
	sc := bufio.NewScanner(r)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, found := strings.Cut(line, "=")
		if !found {
			return nil, fmt.Errorf("line %d: expected KEY=VALUE", lineNo)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, fmt.Errorf("line %d: empty key", lineNo)
		}
		vars[key] = parseDotEnvValue(strings.TrimSpace(value))
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return vars, nil
}

func parseDotEnvValue(v string) string {
	if len(v) >= 2 {
		if v[0] == '\'' && v[len(v)-1] == '\'' {
			return v[1 : len(v)-1]
		}
		if v[0] == '"' && v[len(v)-1] == '"' {
			inner := v[1 : len(v)-1]
			inner = strings.ReplaceAll(inner, `\n`, "\n")
			inner = strings.ReplaceAll(inner, `\r`, "\r")
			inner = strings.ReplaceAll(inner, `\"`, `"`)
			inner = strings.ReplaceAll(inner, `\\`, `\`)
			return inner
		}
	}
	// A bare value ends at an inline comment: " # like this".
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}
