package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadParsesCatalog(t *testing.T) {
	path := writeCatalog(t, `
[profiles.personal]
owner = "user"
hosts = ["macbook", "workstation"]

[profiles.personal.env.OPENAI_API_KEY]
backend = "op"
ref = "op://Private/OpenAI/api-key"

[profiles.personal.tools.codex]
env = "CODEX_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/codex"

[profiles.paperclip-senna]
owner = "service"
hosts = ["morpheos-dev-senna"]
`)

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	personal, ok := got.Profiles["personal"]
	if !ok {
		t.Fatalf("profiles[personal] missing")
	}
	if personal.Owner != "user" {
		t.Fatalf("owner = %q, want user", personal.Owner)
	}
	if strings.Join(personal.Hosts, ",") != "macbook,workstation" {
		t.Fatalf("hosts = %#v", personal.Hosts)
	}
	if personal.Env["OPENAI_API_KEY"] != (Secret{Backend: "op", Ref: "op://Private/OpenAI/api-key"}) {
		t.Fatalf("env[OPENAI_API_KEY] = %#v", personal.Env["OPENAI_API_KEY"])
	}
	if personal.Tools["codex"] != (Tool{Env: "CODEX_HOME", StateDir: "~/.local/state/credctl/profiles/personal/codex"}) {
		t.Fatalf("tools[codex] = %#v", personal.Tools["codex"])
	}
}

func TestLoadValidatesCatalog(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name: "missing profile owner",
			body: `
[profiles.personal]
`,
			wantErr: "owner",
		},
		{
			name: "duplicate profile owner",
			body: `
[profiles.personal]
owner = "user"
owner = "service"
`,
			wantErr: "duplicate assignment",
		},
		{
			name: "duplicate profile hosts",
			body: `
[profiles.personal]
owner = "user"
hosts = ["macbook"]
hosts = ["senna"]
`,
			wantErr: "duplicate assignment",
		},
		{
			name: "invalid owner",
			body: `
[profiles.personal]
owner = "team"
`,
			wantErr: "owner",
		},
		{
			name: "empty host",
			body: `
[profiles.personal]
owner = "user"
hosts = ["macbook", ""]
`,
			wantErr: "host",
		},
		{
			name: "invalid secret env var name",
			body: `
[profiles.personal]
owner = "user"

[profiles.personal.env.openai-key]
backend = "op"
ref = "op://Private/OpenAI/api-key"
`,
			wantErr: "secret",
		},
		{
			name: "missing secret backend",
			body: `
[profiles.personal]
owner = "user"

[profiles.personal.env.OPENAI_API_KEY]
ref = "op://Private/OpenAI/api-key"
`,
			wantErr: "backend",
		},
		{
			name: "missing secret ref",
			body: `
[profiles.personal]
owner = "user"

[profiles.personal.env.OPENAI_API_KEY]
backend = "op"
`,
			wantErr: "ref",
		},
		{
			name: "duplicate secret backend",
			body: `
[profiles.personal]
owner = "user"
hosts = ["macbook"]

[profiles.personal.env.OPENAI_API_KEY]
backend = "op"
backend = "keychain"
ref = "op://Private/OpenAI/api-key"
`,
			wantErr: "duplicate assignment",
		},
		{
			name: "duplicate secret ref",
			body: `
[profiles.personal]
owner = "user"
hosts = ["macbook"]

[profiles.personal.env.OPENAI_API_KEY]
backend = "op"
ref = "op://Private/OpenAI/api-key"
ref = "op://Private/OpenAI/other-key"
`,
			wantErr: "duplicate assignment",
		},
		{
			name: "invalid tool env",
			body: `
[profiles.personal]
owner = "user"

[profiles.personal.tools.codex]
env = "codex-home"
state_dir = "~/.local/state/credctl/profiles/personal/codex"
`,
			wantErr: "env",
		},
		{
			name: "missing tool state dir",
			body: `
[profiles.personal]
owner = "user"

[profiles.personal.tools.codex]
env = "CODEX_HOME"
`,
			wantErr: "state_dir",
		},
		{
			name: "duplicate tool field",
			body: `
[profiles.personal]
owner = "user"
hosts = ["macbook"]

[profiles.personal.tools.codex]
env = "CODEX_HOME"
env = "CODEX_ALT_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/codex"
`,
			wantErr: "duplicate assignment",
		},
		{
			name: "repeated table",
			body: `
[profiles.personal]
owner = "user"

[profiles.personal]
hosts = ["macbook"]
`,
			wantErr: "duplicate table",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeCatalog(t, tt.body)

			_, err := Load(path)
			if err == nil {
				t.Fatalf("Load() error = nil, want containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load() error = %q, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadRequiresExplicitPath(t *testing.T) {
	_, err := Load("")
	if err == nil {
		t.Fatalf("Load(\"\") error = nil")
	}
}

func writeCatalog(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "catalog.toml")
	if err := os.WriteFile(path, []byte(strings.TrimSpace(body)+"\n"), 0o600); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
	return path
}
