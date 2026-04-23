package env

import (
	"sort"
	"strings"
)

var inheritedNames = map[string]struct{}{
	"HOME":            {},
	"LANG":            {},
	"LOGNAME":         {},
	"PATH":            {},
	"SHELL":           {},
	"TERM":            {},
	"TMPDIR":          {},
	"TZ":              {},
	"USER":            {},
	"XDG_RUNTIME_DIR": {},
}

var explicitCredentialNames = map[string]struct{}{
	"ANTHROPIC_API_KEY":              {},
	"AWS_ACCESS_KEY_ID":              {},
	"AWS_SECRET_ACCESS_KEY":          {},
	"GH_TOKEN":                       {},
	"GITHUB_TOKEN":                   {},
	"GOOGLE_APPLICATION_CREDENTIALS": {},
	"OPENAI_API_KEY":                 {},
}

var credentialSuffixes = []string{
	"_KEY",
	"_PASSWORD",
	"_SECRET",
	"_TOKEN",
}

// BuildChild constructs the environment for a profile-scoped child process.
//
// Parent variables are inherited only if they are safelisted and not
// credential-like. Declared secrets, tool environment, and CREDCTL_PROFILE are
// then overlaid in that order. The returned slice is sorted by variable name so
// callers and tests get deterministic output.
func BuildChild(parent []string, declaredSecrets map[string]string, toolEnv map[string]string, profile string) []string {
	child := make(map[string]string)

	for _, entry := range parent {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			continue
		}
		if shouldInherit(name) {
			child[name] = value
		}
	}

	for name, value := range declaredSecrets {
		child[name] = value
	}
	for name, value := range toolEnv {
		child[name] = value
	}
	child["CREDCTL_PROFILE"] = profile

	return sortedEnv(child)
}

func shouldInherit(name string) bool {
	if isCredentialLike(name) {
		return false
	}
	if _, ok := inheritedNames[name]; ok {
		return true
	}
	return strings.HasPrefix(name, "LC_")
}

func isCredentialLike(name string) bool {
	if _, ok := explicitCredentialNames[name]; ok {
		return true
	}
	for _, suffix := range credentialSuffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

func sortedEnv(env map[string]string) []string {
	names := make([]string, 0, len(env))
	for name := range env {
		names = append(names, name)
	}
	sort.Strings(names)

	entries := make([]string, 0, len(names))
	for _, name := range names {
		entries = append(entries, name+"="+env[name])
	}
	return entries
}
