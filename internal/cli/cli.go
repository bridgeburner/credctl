package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bridgeburner/credctl/internal/backend"
	"github.com/bridgeburner/credctl/internal/catalog"
	"github.com/bridgeburner/credctl/internal/env"
	"github.com/bridgeburner/credctl/internal/policy"
)

// Run executes the credctl CLI with explicit stdio writers.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	options, rest, err := parseGlobalFlags(args)
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		return errors.New("missing command")
	}

	catalogPath := options.catalogPath
	if catalogPath == "" {
		catalogPath, err = defaultCatalogPath()
		if err != nil {
			return err
		}
	}

	cat, err := catalog.Load(catalogPath)
	if err != nil {
		return err
	}

	command := rest[0]
	commandArgs := rest[1:]

	switch command {
	case "list":
		return runList(cat, commandArgs, stdout)
	case "which":
		return runWhich(cat, commandArgs, stdout)
	case "preflight":
		return runPreflight(ctx, cat, commandArgs, stdout, backend.NewResolver())
	case "exec":
		return runExec(ctx, cat, commandArgs, backend.NewResolver())
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

type globalOptions struct {
	catalogPath string
}

func parseGlobalFlags(args []string) (globalOptions, []string, error) {
	var options globalOptions

	for len(args) > 0 {
		switch args[0] {
		case "--catalog":
			if len(args) < 2 || args[1] == "" {
				return options, nil, errors.New("--catalog requires a path")
			}
			options.catalogPath = args[1]
			args = args[2:]
		case "--":
			return options, nil, errors.New("missing command before --")
		default:
			if strings.HasPrefix(args[0], "--catalog=") {
				options.catalogPath = strings.TrimPrefix(args[0], "--catalog=")
				if options.catalogPath == "" {
					return options, nil, errors.New("--catalog requires a path")
				}
				args = args[1:]
				continue
			}
			if strings.HasPrefix(args[0], "-") {
				return options, nil, fmt.Errorf("unknown global flag %q", args[0])
			}
			return options, args, nil
		}
	}

	return options, args, nil
}

func defaultCatalogPath() (string, error) {
	if xdgConfigHome := os.Getenv("XDG_CONFIG_HOME"); xdgConfigHome != "" {
		return filepath.Join(xdgConfigHome, "credctl", "catalog.toml"), nil
	}

	home := os.Getenv("HOME")
	if home == "" {
		return "", errors.New("HOME is required to locate default catalog")
	}
	return filepath.Join(home, ".config", "credctl", "catalog.toml"), nil
}

func runList(cat *catalog.Catalog, args []string, stdout io.Writer) error {
	if len(args) != 0 {
		return errors.New("list does not accept arguments")
	}

	names := make([]string, 0, len(cat.Profiles))
	for name := range cat.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		if _, err := fmt.Fprintln(stdout, name); err != nil {
			return err
		}
	}
	return nil
}

func runWhich(cat *catalog.Catalog, args []string, stdout io.Writer) error {
	secretName, profileName, err := parseWhichArgs(args)
	if err != nil {
		return err
	}

	prof, err := lookupProfile(cat, profileName)
	if err != nil {
		return err
	}

	secret, ok := prof.Env[secretName]
	if !ok {
		return fmt.Errorf("secret %q is not declared by profile %q", secretName, profileName)
	}
	if secret.Backend == "" || secret.Ref == "" {
		return fmt.Errorf("secret %q in profile %q is missing backend or ref", secretName, profileName)
	}

	_, err = fmt.Fprintf(stdout, "%s\t%s\n", secret.Backend, secret.Ref)
	return err
}

func parseWhichArgs(args []string) (string, string, error) {
	var secretName string
	var profileName string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--profile":
			if i+1 >= len(args) || args[i+1] == "" {
				return "", "", errors.New("which requires --profile <profile>")
			}
			profileName = args[i+1]
			i++
		case strings.HasPrefix(arg, "--profile="):
			profileName = strings.TrimPrefix(arg, "--profile=")
			if profileName == "" {
				return "", "", errors.New("which requires --profile <profile>")
			}
		case strings.HasPrefix(arg, "-"):
			return "", "", fmt.Errorf("unknown which flag %q", arg)
		default:
			if secretName != "" {
				return "", "", errors.New("which accepts exactly one secret name")
			}
			secretName = arg
		}
	}

	if secretName == "" {
		return "", "", errors.New("which requires a secret name")
	}
	if profileName == "" {
		return "", "", errors.New("which requires --profile <profile>")
	}
	return secretName, profileName, nil
}

func runPreflight(ctx context.Context, cat *catalog.Catalog, args []string, stdout io.Writer, resolver backend.Resolver) error {
	if len(args) != 1 {
		return errors.New("preflight requires exactly one profile")
	}

	prof, err := lookupProfile(cat, args[0])
	if err != nil {
		return err
	}
	if err := validateProfileForHost(args[0], prof); err != nil {
		return err
	}
	if err := ensureStateDirs(args[0], prof); err != nil {
		return err
	}
	secretValues, err := resolveSecrets(ctx, args[0], prof, resolver)
	if err != nil {
		return err
	}
	if _, err := buildChildEnv(args[0], prof, secretValues); err != nil {
		return err
	}

	_, err = fmt.Fprintln(stdout, "ok")
	return err
}

func runExec(ctx context.Context, cat *catalog.Catalog, args []string, resolver backend.Resolver) error {
	profileName, command, commandArgs, err := parseExecArgs(args)
	if err != nil {
		return err
	}

	prof, err := lookupProfile(cat, profileName)
	if err != nil {
		return err
	}
	if err := validateProfileForHost(profileName, prof); err != nil {
		return err
	}
	if err := ensureStateDirs(profileName, prof); err != nil {
		return err
	}

	commandPath, err := resolveCommandPath(command)
	if err != nil {
		return err
	}

	secretValues, err := resolveSecrets(ctx, profileName, prof, resolver)
	if err != nil {
		return err
	}

	childEnv, err := buildChildEnv(profileName, prof, secretValues)
	if err != nil {
		return err
	}

	argv := append([]string{command}, commandArgs...)
	return execProcess(commandPath, argv, childEnv)
}

func parseExecArgs(args []string) (string, string, []string, error) {
	if len(args) < 2 {
		return "", "", nil, errors.New("exec requires <profile> -- <cmd> [args...]")
	}
	profileName := args[0]
	if args[1] != "--" {
		return "", "", nil, errors.New("exec requires -- before command")
	}
	if len(args) < 3 || args[2] == "" {
		return "", "", nil, errors.New("exec requires a command after --")
	}

	return profileName, args[2], args[3:], nil
}

func resolveCommandPath(command string) (string, error) {
	if strings.Contains(command, "/") {
		return command, nil
	}

	path, err := exec.LookPath(command)
	if err != nil {
		return "", fmt.Errorf("resolve command %q: %w", command, err)
	}
	return path, nil
}

func lookupProfile(cat *catalog.Catalog, name string) (catalog.Profile, error) {
	prof, ok := cat.Profiles[name]
	if !ok {
		return catalog.Profile{}, fmt.Errorf("profile %q not found", name)
	}
	return prof, nil
}

func validateProfileForHost(profileName string, prof catalog.Profile) error {
	return policy.ValidateCurrentHostPolicy(profileName, policy.Owner(prof.Owner), prof.Hosts)
}

func ensureStateDirs(profileName string, prof catalog.Profile) error {
	toolNames := make([]string, 0, len(prof.Tools))
	for toolName := range prof.Tools {
		toolNames = append(toolNames, toolName)
	}
	sort.Strings(toolNames)

	for _, toolName := range toolNames {
		tool := prof.Tools[toolName]
		if tool.Env == "" || tool.StateDir == "" {
			return fmt.Errorf("tool %q in profile %q is missing env or state_dir", toolName, profileName)
		}

		stateDir, err := expandHome(tool.StateDir)
		if err != nil {
			return fmt.Errorf("tool %q state_dir: %w", toolName, err)
		}

		if err := ensureStateDir(toolName, stateDir); err != nil {
			return err
		}
	}
	return nil
}

func ensureStateDir(toolName string, stateDir string) error {
	_, lstatErr := os.Lstat(stateDir)
	if lstatErr == nil {
		return validateExistingStateDir(toolName, stateDir)
	}
	if !errors.Is(lstatErr, os.ErrNotExist) {
		return fmt.Errorf("tool %q state path %q: %w", toolName, stateDir, lstatErr)
	}
	if !isUnderHome(stateDir) {
		return fmt.Errorf("tool %q state_dir %q is missing and is not under HOME", toolName, stateDir)
	}
	if err := rejectSymlinkedParentsUnderHome(stateDir); err != nil {
		return fmt.Errorf("tool %q state_dir %q: %w", toolName, stateDir, err)
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return fmt.Errorf("create tool %q state_dir %q: %w", toolName, stateDir, err)
	}
	return validateExistingStateDir(toolName, stateDir)
}

func validateExistingStateDir(toolName string, stateDir string) error {
	lstatInfo, err := os.Lstat(stateDir)
	if err != nil {
		return fmt.Errorf("tool %q state path %q: %w", toolName, stateDir, err)
	}
	if lstatInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("tool %q state path %q is a symlink", toolName, stateDir)
	}

	info, err := os.Stat(stateDir)
	if err != nil {
		return fmt.Errorf("tool %q state path %q: %w", toolName, stateDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("tool %q state path %q is not a directory", toolName, stateDir)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("tool %q state path %q permissions %03o are not private", toolName, stateDir, info.Mode().Perm())
	}
	return nil
}

func rejectSymlinkedParentsUnderHome(path string) error {
	home := os.Getenv("HOME")
	if home == "" {
		return errors.New("HOME is required")
	}

	absHome, err := filepath.Abs(home)
	if err != nil {
		return fmt.Errorf("resolve HOME: %w", err)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve state_dir: %w", err)
	}

	homeInfo, err := os.Lstat(absHome)
	if err != nil {
		return fmt.Errorf("inspect HOME %q: %w", absHome, err)
	}
	if homeInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("HOME %q is a symlink", absHome)
	}
	if !homeInfo.IsDir() {
		return fmt.Errorf("HOME %q is not a directory", absHome)
	}

	parentRel, err := filepath.Rel(absHome, filepath.Dir(absPath))
	if err != nil {
		return fmt.Errorf("compare state_dir parent with HOME: %w", err)
	}
	if parentRel == "." {
		return nil
	}

	current := absHome
	for _, component := range strings.Split(parentRel, string(filepath.Separator)) {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		switch {
		case err == nil:
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("parent component %q is a symlink", current)
			}
			if !info.IsDir() {
				return fmt.Errorf("parent component %q is not a directory", current)
			}
		case errors.Is(err, os.ErrNotExist):
			continue
		default:
			return fmt.Errorf("inspect parent component %q: %w", current, err)
		}
	}
	return nil
}

func resolveSecrets(ctx context.Context, profileName string, prof catalog.Profile, resolver backend.Resolver) (map[string]string, error) {
	values := make(map[string]string, len(prof.Env))
	names := make([]string, 0, len(prof.Env))
	for name := range prof.Env {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		secret := prof.Env[name]
		if secret.Backend == "" || secret.Ref == "" {
			return nil, fmt.Errorf("secret %q in profile %q is missing backend or ref", name, profileName)
		}

		value, err := resolver.Resolve(ctx, secret.Backend, secret.Ref)
		if err != nil {
			return nil, fmt.Errorf("resolve secret %q for profile %q: %w", name, profileName, err)
		}
		if value == "" {
			return nil, fmt.Errorf("secret %q for profile %q resolved to an empty value", name, profileName)
		}
		if strings.Contains(value, "\x00") {
			return nil, fmt.Errorf("secret %q for profile %q contains a NUL byte", name, profileName)
		}
		values[name] = value
	}
	return values, nil
}

func buildChildEnv(profileName string, prof catalog.Profile, secretValues map[string]string) ([]string, error) {
	toolEnv := make(map[string]string, len(prof.Tools))
	toolEnvOwners := make(map[string]string, len(prof.Tools))
	toolNames := make([]string, 0, len(prof.Tools))
	for toolName := range prof.Tools {
		toolNames = append(toolNames, toolName)
	}
	sort.Strings(toolNames)

	for _, toolName := range toolNames {
		tool := prof.Tools[toolName]
		stateDir, err := expandHome(tool.StateDir)
		if err != nil {
			return nil, fmt.Errorf("tool %q state_dir: %w", toolName, err)
		}
		if tool.Env == "CREDCTL_PROFILE" {
			return nil, fmt.Errorf("tool %q env %q is reserved", toolName, tool.Env)
		}
		if isCoreInheritedEnv(tool.Env) {
			return nil, fmt.Errorf("tool %q env %q conflicts with inherited environment variable", toolName, tool.Env)
		}
		if _, exists := secretValues[tool.Env]; exists {
			return nil, fmt.Errorf("tool %q env %q conflicts with a declared secret", toolName, tool.Env)
		}
		if existingTool, exists := toolEnvOwners[tool.Env]; exists {
			return nil, fmt.Errorf("duplicate tool env %q used by tools %q and %q", tool.Env, existingTool, toolName)
		}
		toolEnvOwners[tool.Env] = toolName
		toolEnv[tool.Env] = stateDir
	}
	return env.BuildChild(os.Environ(), secretValues, toolEnv, profileName), nil
}

func isCoreInheritedEnv(name string) bool {
	switch name {
	case "HOME", "LANG", "LOGNAME", "PATH", "SHELL", "TERM", "TMPDIR", "TZ", "USER", "XDG_RUNTIME_DIR":
		return true
	default:
		return strings.HasPrefix(name, "LC_")
	}
}

func expandHome(path string) (string, error) {
	if path == "" {
		return "", errors.New("empty path")
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home := os.Getenv("HOME")
		if home == "" {
			return "", errors.New("HOME is required to expand ~")
		}
		if path == "~" {
			return home, nil
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

func isUnderHome(path string) bool {
	home := os.Getenv("HOME")
	if home == "" {
		return false
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	absHome, err := filepath.Abs(home)
	if err != nil {
		return false
	}

	rel, err := filepath.Rel(absHome, absPath)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}
