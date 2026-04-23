package env

import (
	"reflect"
	"testing"
)

func TestBuildChild(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		parent          []string
		declaredSecrets map[string]string
		toolEnv         map[string]string
		profile         string
		want            []string
	}{
		{
			name: "inherits only safelisted parent variables",
			parent: []string{
				"PATH=/usr/bin",
				"HOME=/Users/alice",
				"USER=alice",
				"PWD=/repo",
				"EDITOR=vim",
				"LC_ALL=en_US.UTF-8",
				"LC_SECRET=drop-me",
				"LANG=en_US.UTF-8",
				"TERM=xterm-256color",
			},
			profile: "personal",
			want: []string{
				"CREDCTL_PROFILE=personal",
				"HOME=/Users/alice",
				"LANG=en_US.UTF-8",
				"LC_ALL=en_US.UTF-8",
				"PATH=/usr/bin",
				"TERM=xterm-256color",
				"USER=alice",
			},
		},
		{
			name: "drops parent credentials and injects declared values",
			parent: []string{
				"PATH=/usr/bin",
				"OPENAI_API_KEY=ambient-openai",
				"GH_TOKEN=ambient-gh",
				"AWS_SECRET_ACCESS_KEY=ambient-aws",
				"GOOGLE_APPLICATION_CREDENTIALS=/tmp/ambient.json",
				"MY_PASSWORD=ambient-password",
			},
			declaredSecrets: map[string]string{
				"GH_TOKEN":       "declared-gh",
				"OPENAI_API_KEY": "declared-openai",
			},
			toolEnv: map[string]string{
				"MY_PASSWORD":                    "tool-password",
				"GOOGLE_APPLICATION_CREDENTIALS": "/tmp/tool.json",
			},
			profile: "apex",
			want: []string{
				"CREDCTL_PROFILE=apex",
				"GH_TOKEN=declared-gh",
				"GOOGLE_APPLICATION_CREDENTIALS=/tmp/tool.json",
				"MY_PASSWORD=tool-password",
				"OPENAI_API_KEY=declared-openai",
				"PATH=/usr/bin",
			},
		},
		{
			name: "tool env overrides declared secrets and parent env",
			parent: []string{
				"PATH=/bin",
				"TMPDIR=/tmp/parent",
				"CODEX_HOME=/ambient/codex",
			},
			declaredSecrets: map[string]string{
				"SHARED_TOKEN": "secret-value",
				"TMPDIR":       "/tmp/secret",
			},
			toolEnv: map[string]string{
				"CODEX_HOME":   "/state/codex",
				"SHARED_TOKEN": "tool-value",
				"TMPDIR":       "/tmp/tool",
			},
			profile: "paperclip-senna",
			want: []string{
				"CODEX_HOME=/state/codex",
				"CREDCTL_PROFILE=paperclip-senna",
				"PATH=/bin",
				"SHARED_TOKEN=tool-value",
				"TMPDIR=/tmp/tool",
			},
		},
		{
			name: "uses last parent value for duplicate safelisted names",
			parent: []string{
				"PATH=/first",
				"PATH=/second",
				"HOME=/home/first",
				"HOME=/home/second",
				"MALFORMED",
			},
			profile: "personal",
			want: []string{
				"CREDCTL_PROFILE=personal",
				"HOME=/home/second",
				"PATH=/second",
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := BuildChild(tt.parent, tt.declaredSecrets, tt.toolEnv, tt.profile)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("BuildChild() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
