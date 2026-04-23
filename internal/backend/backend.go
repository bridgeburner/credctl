package backend

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

const (
	NameOP           = "op"
	NameGCPSecretMgr = "gcp-sm"
)

// Resolver resolves a backend reference into a secret value.
type Resolver interface {
	Resolve(ctx context.Context, backend string, ref string) (string, error)
}

// CommandRunner runs one external backend command.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// CommandRunnerFunc adapts a function to CommandRunner.
type CommandRunnerFunc func(ctx context.Context, name string, args ...string) ([]byte, error)

func (f CommandRunnerFunc) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return f(ctx, name, args...)
}

// CommandResolver resolves secrets by invoking backend CLIs.
type CommandResolver struct {
	Runner CommandRunner
}

// NewResolver returns the default command-backed resolver.
func NewResolver() Resolver {
	return CommandResolver{Runner: ExecCommandRunner{}}
}

func (r CommandResolver) Resolve(ctx context.Context, backendName string, ref string) (string, error) {
	runner := r.Runner
	if runner == nil {
		runner = ExecCommandRunner{}
	}

	var (
		name string
		args []string
	)

	switch backendName {
	case NameOP:
		name = "op"
		args = []string{"read", ref}
	case NameGCPSecretMgr:
		name = "gcloud"
		args = gcpSecretManagerArgs(ref)
	default:
		return "", fmt.Errorf("unsupported secret backend %q", backendName)
	}

	output, err := runner.Run(ctx, name, args...)
	if err != nil {
		return "", fmt.Errorf("resolve secret from backend %q: command failed: %w", backendName, err)
	}

	value := strings.TrimRight(string(output), "\r\n")
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("resolve secret from backend %q: empty output", backendName)
	}

	return value, nil
}

// ExecCommandRunner executes backend CLIs without invoking a shell.
type ExecCommandRunner struct{}

func (ExecCommandRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

type gcpSecretManagerRef struct {
	project string
	secret  string
	version string
}

func gcpSecretManagerArgs(ref string) []string {
	parsed, ok := parseGCPSecretManagerRef(ref)
	if !ok {
		return []string{"secrets", "versions", "access", ref}
	}

	return []string{
		"secrets",
		"versions",
		"access",
		parsed.version,
		"--secret",
		parsed.secret,
		"--project",
		parsed.project,
	}
}

func parseGCPSecretManagerRef(ref string) (gcpSecretManagerRef, bool) {
	parts := strings.Split(ref, "/")
	if len(parts) != 6 {
		return gcpSecretManagerRef{}, false
	}
	if parts[0] != "projects" || parts[2] != "secrets" || parts[4] != "versions" {
		return gcpSecretManagerRef{}, false
	}
	if parts[1] == "" || parts[3] == "" || parts[5] == "" {
		return gcpSecretManagerRef{}, false
	}

	return gcpSecretManagerRef{
		project: parts[1],
		secret:  parts[3],
		version: parts[5],
	}, true
}

// SecretRef identifies one fake backend reference.
type SecretRef struct {
	Backend string
	Ref     string
}

// FakeResolver is an in-memory resolver for tests.
type FakeResolver struct {
	Values map[SecretRef]string
	Errors map[SecretRef]error
}

func (r FakeResolver) Resolve(_ context.Context, backendName string, ref string) (string, error) {
	key := SecretRef{Backend: backendName, Ref: ref}
	if err := r.Errors[key]; err != nil {
		return "", err
	}
	value, ok := r.Values[key]
	if !ok {
		return "", errors.New("fake resolver has no value for secret reference")
	}
	return value, nil
}
