package agent

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// ParseEnvFile reads KEY=VALUE lines (the agent.env the hub generates).
// Blank lines and # comments are skipped; a UTF-8 BOM and CR line endings
// are tolerated because Windows editors and PowerShell produce them; a
// value wrapped in matching single or double quotes is unwrapped.
func ParseEnvFile(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimRight(sc.Text(), "\r")
		if n == 1 {
			line = strings.TrimPrefix(line, "\xef\xbb\xbf")
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("satır %d: KEY=DEĞER bekleniyordu", n)
		}
		val = strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '\'' || val[0] == '"') && val[len(val)-1] == val[0] {
			val = val[1 : len(val)-1]
		}
		out[key] = val
	}
	return out, sc.Err()
}

// ApplyEnvFile loads path into the process environment; file values take
// precedence over variables already set.
func ApplyEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("env dosyası: %w", err)
	}
	defer f.Close()
	m, err := ParseEnvFile(f)
	if err != nil {
		return fmt.Errorf("env dosyası %s: %w", path, err)
	}
	for k, v := range m {
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}
	return nil
}
