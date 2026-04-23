package catalog

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode"
)

// Catalog is the typed representation of a credctl TOML catalog.
type Catalog struct {
	Profiles map[string]Profile
}

// Profile describes the credentials and tool state exposed for one profile.
type Profile struct {
	Owner string
	Hosts []string
	Env   map[string]Secret
	Tools map[string]Tool
}

// Secret points to one backend-managed secret value.
type Secret struct {
	Backend string
	Ref     string
}

// Tool describes one tool-specific state directory environment binding.
type Tool struct {
	Env      string
	StateDir string
}

type tableKind int

const (
	tableNone tableKind = iota
	tableProfile
	tableSecret
	tableTool
)

type tableRef struct {
	kind    tableKind
	profile string
	name    string
}

type assignmentKey struct {
	table tableRef
	key   string
}

// Load reads and parses a TOML catalog from an explicit path.
func Load(path string) (*Catalog, error) {
	if path == "" {
		return nil, fmt.Errorf("catalog path is required")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read catalog %q: %w", path, err)
	}

	catalog, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse catalog %q: %w", path, err)
	}
	if err := catalog.validate(); err != nil {
		return nil, fmt.Errorf("validate catalog %q: %w", path, err)
	}
	return catalog, nil
}

func parse(data []byte) (*Catalog, error) {
	catalog := &Catalog{Profiles: map[string]Profile{}}
	current := tableRef{kind: tableNone}
	seenTables := map[tableRef]struct{}{}
	seenAssignments := map[assignmentKey]struct{}{}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := strings.TrimSpace(stripComment(scanner.Text()))
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "[") {
			ref, err := parseTable(line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNumber, err)
			}
			if _, ok := seenTables[ref]; ok {
				return nil, fmt.Errorf("line %d: duplicate table %q", lineNumber, tablePath(ref))
			}
			seenTables[ref] = struct{}{}
			current = ref
			catalog.ensureProfile(ref.profile)
			continue
		}

		key, value, ok := splitAssignment(line)
		if !ok {
			return nil, fmt.Errorf("line %d: expected key = value", lineNumber)
		}
		assignment := assignmentKey{table: current, key: key}
		if _, ok := seenAssignments[assignment]; ok {
			return nil, fmt.Errorf("line %d: duplicate assignment %q in table %q", lineNumber, key, tablePath(current))
		}
		if err := catalog.assign(current, key, value); err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNumber, err)
		}
		seenAssignments[assignment] = struct{}{}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return catalog, nil
}

func tablePath(ref tableRef) string {
	switch ref.kind {
	case tableProfile:
		return "profiles." + ref.profile
	case tableSecret:
		return "profiles." + ref.profile + ".env." + ref.name
	case tableTool:
		return "profiles." + ref.profile + ".tools." + ref.name
	default:
		return ""
	}
}

func parseTable(line string) (tableRef, error) {
	if !strings.HasSuffix(line, "]") {
		return tableRef{}, fmt.Errorf("malformed table header")
	}

	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
	parts := strings.Split(inner, ".")
	for _, part := range parts {
		if part == "" {
			return tableRef{}, fmt.Errorf("table path contains an empty segment")
		}
	}

	if len(parts) == 2 && parts[0] == "profiles" {
		if parts[1] == "" {
			return tableRef{}, fmt.Errorf("profile name is empty")
		}
		return tableRef{kind: tableProfile, profile: parts[1]}, nil
	}
	if len(parts) == 4 && parts[0] == "profiles" && parts[2] == "env" {
		return tableRef{kind: tableSecret, profile: parts[1], name: parts[3]}, nil
	}
	if len(parts) == 4 && parts[0] == "profiles" && parts[2] == "tools" {
		return tableRef{kind: tableTool, profile: parts[1], name: parts[3]}, nil
	}

	return tableRef{}, fmt.Errorf("unsupported table %q", inner)
}

func splitAssignment(line string) (string, string, bool) {
	index := strings.Index(line, "=")
	if index < 0 {
		return "", "", false
	}

	key := strings.TrimSpace(line[:index])
	value := strings.TrimSpace(line[index+1:])
	return key, value, key != "" && value != ""
}

func (c *Catalog) assign(ref tableRef, key string, value string) error {
	if ref.kind == tableNone {
		return fmt.Errorf("assignment outside a table")
	}

	profile := c.ensureProfile(ref.profile)
	switch ref.kind {
	case tableProfile:
		switch key {
		case "owner":
			owner, err := parseString(value)
			if err != nil {
				return fmt.Errorf("owner: %w", err)
			}
			profile.Owner = owner
		case "hosts":
			hosts, err := parseStringArray(value)
			if err != nil {
				return fmt.Errorf("hosts: %w", err)
			}
			profile.Hosts = hosts
		default:
			return fmt.Errorf("unsupported profile field %q", key)
		}
	case tableSecret:
		secret := profile.Env[ref.name]
		parsed, err := parseString(value)
		if err != nil {
			return fmt.Errorf("secret %q field %q: %w", ref.name, key, err)
		}
		switch key {
		case "backend":
			secret.Backend = parsed
		case "ref":
			secret.Ref = parsed
		default:
			return fmt.Errorf("unsupported secret field %q", key)
		}
		profile.Env[ref.name] = secret
	case tableTool:
		tool := profile.Tools[ref.name]
		parsed, err := parseString(value)
		if err != nil {
			return fmt.Errorf("tool %q field %q: %w", ref.name, key, err)
		}
		switch key {
		case "env":
			tool.Env = parsed
		case "state_dir":
			tool.StateDir = parsed
		default:
			return fmt.Errorf("unsupported tool field %q", key)
		}
		profile.Tools[ref.name] = tool
	default:
		return fmt.Errorf("unsupported table")
	}
	c.Profiles[ref.profile] = profile

	return nil
}

func (c *Catalog) ensureProfile(name string) Profile {
	profile, ok := c.Profiles[name]
	if !ok {
		profile = Profile{
			Env:   map[string]Secret{},
			Tools: map[string]Tool{},
		}
	} else {
		if profile.Env == nil {
			profile.Env = map[string]Secret{}
		}
		if profile.Tools == nil {
			profile.Tools = map[string]Tool{}
		}
	}
	c.Profiles[name] = profile
	return profile
}

func parseString(value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("string is empty")
	}
	if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") && len(value) >= 2 {
		return value[1 : len(value)-1], nil
	}
	if !strings.HasPrefix(value, "\"") {
		return "", fmt.Errorf("expected quoted string")
	}

	parsed, err := strconv.Unquote(value)
	if err != nil {
		return "", err
	}
	return parsed, nil
}

func parseStringArray(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "[") || !strings.HasSuffix(value, "]") {
		return nil, fmt.Errorf("expected string array")
	}

	body := strings.TrimSpace(value[1 : len(value)-1])
	if body == "" {
		return []string{}, nil
	}

	var values []string
	for body != "" {
		body = strings.TrimSpace(body)
		token, rest, err := takeQuotedString(body)
		if err != nil {
			return nil, err
		}
		parsed, err := parseString(token)
		if err != nil {
			return nil, err
		}
		values = append(values, parsed)

		rest = strings.TrimSpace(rest)
		if rest == "" {
			break
		}
		if !strings.HasPrefix(rest, ",") {
			return nil, fmt.Errorf("expected comma after array value")
		}
		body = strings.TrimSpace(rest[1:])
	}

	return values, nil
}

func takeQuotedString(value string) (string, string, error) {
	if value == "" || (value[0] != '"' && value[0] != '\'') {
		return "", "", fmt.Errorf("expected quoted string")
	}

	quote := value[0]
	escaped := false
	for i := 1; i < len(value); i++ {
		ch := value[i]
		if quote == '"' && ch == '\\' && !escaped {
			escaped = true
			continue
		}
		if ch == quote && !escaped {
			return value[:i+1], value[i+1:], nil
		}
		escaped = false
	}

	return "", "", fmt.Errorf("unterminated string")
}

func stripComment(line string) string {
	inString := byte(0)
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case inString == '"' && ch == '\\' && !escaped:
			escaped = true
			continue
		case inString != 0 && ch == inString && !escaped:
			inString = 0
		case inString == 0 && (ch == '"' || ch == '\''):
			inString = ch
		case inString == 0 && ch == '#':
			return line[:i]
		}
		escaped = false
	}
	return line
}

func (c *Catalog) validate() error {
	for name, profile := range c.Profiles {
		if name == "" {
			return fmt.Errorf("profile name is empty")
		}
		if profile.Owner != "user" && profile.Owner != "service" {
			return fmt.Errorf("profile %q owner must be user or service", name)
		}
		for _, host := range profile.Hosts {
			if host == "" {
				return fmt.Errorf("profile %q host name is empty", name)
			}
		}
		for name, secret := range profile.Env {
			if !isEnvVarName(name) {
				return fmt.Errorf("secret %q is not a valid env var name", name)
			}
			if secret.Backend == "" {
				return fmt.Errorf("secret %q backend is required", name)
			}
			if secret.Ref == "" {
				return fmt.Errorf("secret %q ref is required", name)
			}
		}
		for name, tool := range profile.Tools {
			if !isEnvVarName(tool.Env) {
				return fmt.Errorf("tool %q env is not a valid env var name", name)
			}
			if tool.StateDir == "" {
				return fmt.Errorf("tool %q state_dir is required", name)
			}
		}
	}
	return nil
}

func isEnvVarName(name string) bool {
	if name == "" {
		return false
	}

	for index, char := range name {
		if char > unicode.MaxASCII {
			return false
		}
		if index == 0 && isASCIIDigit(char) {
			return false
		}
		if char != '_' && !isASCIIUpper(char) && !isASCIIDigit(char) {
			return false
		}
	}
	return true
}

func isASCIIUpper(char rune) bool {
	return char >= 'A' && char <= 'Z'
}

func isASCIIDigit(char rune) bool {
	return char >= '0' && char <= '9'
}
