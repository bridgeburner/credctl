package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/bridgeburner/credctl/internal/backend"
	"github.com/bridgeburner/credctl/internal/catalog"
)

func TestRunListUsesCatalogFlag(t *testing.T) {
	catalogPath := writeCatalog(t, `
[profiles.personal]
owner = "service"
hosts = []

[profiles.apex]
owner = "user"
hosts = []
`)

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"--catalog", catalogPath, "list"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	got := stdout.String()
	if got != "apex\npersonal\n" {
		t.Fatalf("stdout = %q, want sorted profile names", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunUsesDefaultCatalogPath(t *testing.T) {
	xdgConfigHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgConfigHome)
	t.Setenv("HOME", t.TempDir())

	catalogPath := filepath.Join(xdgConfigHome, "credctl", "catalog.toml")
	if err := os.MkdirAll(filepath.Dir(catalogPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catalogPath, []byte(`
[profiles.defaulted]
owner = "service"
hosts = []
`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"list"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if got := stdout.String(); got != "defaulted\n" {
		t.Fatalf("stdout = %q, want defaulted profile", got)
	}
}

func TestRunWhichPrintsBackendReferenceOnly(t *testing.T) {
	catalogPath := writeCatalog(t, `
[profiles.personal]
owner = "user"
hosts = []

[profiles.personal.env.OPENAI_API_KEY]
backend = "op"
ref = "op://Private/OpenAI/api-key"
`)

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"--catalog", catalogPath, "which", "OPENAI_API_KEY", "--profile", "personal"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if got := stdout.String(); got != "op\top://Private/OpenAI/api-key\n" {
		t.Fatalf("stdout = %q, want backend and ref", got)
	}
	if strings.Contains(stdout.String(), "secret") {
		t.Fatalf("stdout appears to contain a secret value: %q", stdout.String())
	}
}

func TestRunPreflightCreatesDeclaredStateDirUnderHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	stateDir := filepath.Join(home, ".local", "state", "credctl", "profiles", "personal", "codex")
	catalogPath := writeCatalog(t, profileTableForCurrentHost(t, "personal", "service")+`
[profiles.personal.tools.codex]
env = "CODEX_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/codex"
`)

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"--catalog", catalogPath, "preflight", "personal"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	info, statErr := os.Stat(stateDir)
	if statErr != nil {
		t.Fatalf("state dir was not created: %v", statErr)
	}
	if !info.IsDir() {
		t.Fatalf("state path is not a directory")
	}
	if got := stdout.String(); got != "ok\n" {
		t.Fatalf("stdout = %q, want ok", got)
	}
}

func TestRunPreflightRejectsExistingStateDirSymlink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	target := t.TempDir()
	stateDir := filepath.Join(home, ".local", "state", "credctl", "profiles", "personal", "codex")
	if err := os.MkdirAll(filepath.Dir(stateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, stateDir); err != nil {
		t.Fatal(err)
	}
	catalogPath := writeCatalog(t, profileTableForCurrentHost(t, "personal", "service")+`
[profiles.personal.tools.codex]
env = "CODEX_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/codex"
`)

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"--catalog", catalogPath, "preflight", "personal"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("Run returned nil error, want symlink rejection")
	}
	if !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("error = %q, want symlink rejection", err.Error())
	}
}

func TestRunPreflightRejectsExistingStateDirWithNonPrivatePermissions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	stateDir := filepath.Join(home, ".local", "state", "credctl", "profiles", "personal", "codex")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	catalogPath := writeCatalog(t, profileTableForCurrentHost(t, "personal", "service")+`
[profiles.personal.tools.codex]
env = "CODEX_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/codex"
`)

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"--catalog", catalogPath, "preflight", "personal"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("Run returned nil error, want permissions rejection")
	}
	if !strings.Contains(err.Error(), "permissions") {
		t.Fatalf("error = %q, want permissions rejection", err.Error())
	}
}

func TestRunPreflightRejectsSymlinkedParentForMissingStateDirUnderHome(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	t.Setenv("HOME", home)
	localLink := filepath.Join(home, ".local")
	if err := os.Symlink(outside, localLink); err != nil {
		t.Fatal(err)
	}
	catalogPath := writeCatalog(t, profileTableForCurrentHost(t, "personal", "service")+`
[profiles.personal.tools.codex]
env = "CODEX_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/codex"
`)

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"--catalog", catalogPath, "preflight", "personal"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("Run returned nil error, want symlinked parent rejection")
	}
	if !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("error = %q, want symlinked parent rejection", err.Error())
	}
	if _, statErr := os.Stat(filepath.Join(outside, "state", "credctl", "profiles", "personal", "codex")); !os.IsNotExist(statErr) {
		t.Fatalf("state dir outside HOME stat error = %v, want not exist", statErr)
	}
}

func TestRunPreflightRejectsToolEnvSecretCollision(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cat := loadCatalog(t, profileTableForCurrentHost(t, "personal", "service")+`
[profiles.personal.env.CODEX_HOME]
backend = "op"
ref = "op://Private/Codex/home"

[profiles.personal.tools.codex]
env = "CODEX_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/codex"
`)

	var stdout bytes.Buffer
	err := runPreflight(context.Background(), cat, []string{"personal"}, &stdout, backend.FakeResolver{
		Values: map[backend.SecretRef]string{
			{Backend: "op", Ref: "op://Private/Codex/home"}: "secret-home",
		},
	})
	if err == nil {
		t.Fatal("runPreflight returned nil error, want env conflict")
	}
	if !strings.Contains(err.Error(), "conflicts with a declared secret") {
		t.Fatalf("error = %q, want declared secret collision", err.Error())
	}
}

func TestRunPreflightRejectsDuplicateToolEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cat := loadCatalog(t, profileTableForCurrentHost(t, "personal", "service")+`
[profiles.personal.tools.codex]
env = "CODEX_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/codex"

[profiles.personal.tools.claude]
env = "CODEX_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/claude"
`)

	var stdout bytes.Buffer
	err := runPreflight(context.Background(), cat, []string{"personal"}, &stdout, backend.FakeResolver{})
	if err == nil {
		t.Fatal("runPreflight returned nil error, want duplicate tool env")
	}
	if !strings.Contains(err.Error(), "duplicate tool env") {
		t.Fatalf("error = %q, want duplicate tool env", err.Error())
	}
}

func TestBuildChildEnvRejectsReservedToolEnvVars(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	tests := []struct {
		name    string
		toolEnv string
		want    string
	}{
		{name: "credctl profile", toolEnv: "CREDCTL_PROFILE", want: "reserved"},
		{name: "path", toolEnv: "PATH", want: "inherited"},
		{name: "home", toolEnv: "HOME", want: "inherited"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := buildChildEnv("personal", catalog.Profile{
				Tools: map[string]catalog.Tool{
					"tool": {
						Env:      tt.toolEnv,
						StateDir: "~/.local/state/credctl/profiles/personal/tool",
					},
				},
			}, map[string]string{})
			if err == nil {
				t.Fatal("buildChildEnv returned nil error, want reserved env rejection")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestRunExecRequiresSeparatorBeforeCommand(t *testing.T) {
	catalogPath := writeCatalog(t, `
[profiles.personal]
owner = "user"
hosts = []
`)

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"--catalog", catalogPath, "exec", "personal", "env"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("Run returned nil error, want separator error")
	}
	if !strings.Contains(err.Error(), "requires -- before command") {
		t.Fatalf("error = %q, want separator error", err.Error())
	}
}

func TestResolveCommandPathSearchesPATH(t *testing.T) {
	binDir := t.TempDir()
	commandPath := filepath.Join(binDir, "fake-command")
	if err := os.WriteFile(commandPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)

	got, err := resolveCommandPath("fake-command")
	if err != nil {
		t.Fatalf("resolveCommandPath returned error: %v", err)
	}
	if got != commandPath {
		t.Fatalf("resolveCommandPath = %q, want %q", got, commandPath)
	}
}

func writeCatalog(t *testing.T, contents string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "catalog.toml")
	if err := os.WriteFile(path, []byte(strings.TrimSpace(contents)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func loadCatalog(t *testing.T, contents string) *catalog.Catalog {
	t.Helper()

	cat, err := catalog.Load(writeCatalog(t, contents))
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func profileTableForCurrentHost(t *testing.T, profileName string, owner string) string {
	t.Helper()

	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	return "[profiles." + profileName + "]\nowner = " + strconv.Quote(owner) + "\nhosts = [" + strconv.Quote(hostname) + "]\n"
}
