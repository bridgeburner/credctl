package backend

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestResolveGCPSecretManagerRefUsesParsedCommand(t *testing.T) {
	var gotName string
	var gotArgs []string
	resolver := CommandResolver{
		Runner: CommandRunnerFunc(func(_ context.Context, name string, args ...string) ([]byte, error) {
			gotName = name
			gotArgs = append([]string(nil), args...)
			return []byte("secret-value\n"), nil
		}),
	}

	value, err := resolver.Resolve(context.Background(), "gcp-sm", "projects/apex-dev/secrets/openai-key/versions/latest")
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}

	if value != "secret-value" {
		t.Fatalf("Resolve value = %q, want %q", value, "secret-value")
	}
	if gotName != "gcloud" {
		t.Fatalf("command name = %q, want %q", gotName, "gcloud")
	}
	wantArgs := []string{"secrets", "versions", "access", "latest", "--secret", "openai-key", "--project", "apex-dev"}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("command args = %#v, want %#v", gotArgs, wantArgs)
	}
}

func TestParseGCPSecretManagerRef(t *testing.T) {
	tests := []struct {
		name   string
		ref    string
		want   gcpSecretManagerRef
		wantOK bool
	}{
		{
			name: "canonical ref",
			ref:  "projects/apex-dev/secrets/openai-key/versions/latest",
			want: gcpSecretManagerRef{
				project: "apex-dev",
				secret:  "openai-key",
				version: "latest",
			},
			wantOK: true,
		},
		{
			name:   "missing version",
			ref:    "projects/apex-dev/secrets/openai-key/versions/",
			wantOK: false,
		},
		{
			name:   "wrong shape",
			ref:    "apex-dev/openai-key/latest",
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseGCPSecretManagerRef(tt.ref)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if got != tt.want {
				t.Fatalf("parsed ref = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestResolveOPRejectsEmptyOutput(t *testing.T) {
	resolver := CommandResolver{
		Runner: CommandRunnerFunc(func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name != "op" {
				t.Fatalf("command name = %q, want op", name)
			}
			wantArgs := []string{"read", "op://Private/OpenAI/api-key"}
			if !reflect.DeepEqual(args, wantArgs) {
				t.Fatalf("command args = %#v, want %#v", args, wantArgs)
			}
			return []byte("\n\t "), nil
		}),
	}

	_, err := resolver.Resolve(context.Background(), "op", "op://Private/OpenAI/api-key")
	if err == nil {
		t.Fatal("Resolve returned nil error for empty output")
	}
	if strings.Contains(err.Error(), "op://Private/OpenAI/api-key") {
		t.Fatalf("error includes backend ref: %v", err)
	}
}

func TestCommandErrorsDoNotIncludeCommandOutput(t *testing.T) {
	resolver := CommandResolver{
		Runner: CommandRunnerFunc(func(_ context.Context, _ string, _ ...string) ([]byte, error) {
			return []byte("secret-value"), errors.New("backend failed")
		}),
	}

	_, err := resolver.Resolve(context.Background(), "op", "op://Private/OpenAI/api-key")
	if err == nil {
		t.Fatal("Resolve returned nil error for failed command")
	}
	if strings.Contains(err.Error(), "secret-value") {
		t.Fatalf("error includes command output: %v", err)
	}
}

func TestFakeResolverReturnsConfiguredValues(t *testing.T) {
	resolver := FakeResolver{
		Values: map[SecretRef]string{
			{Backend: "op", Ref: "op://Private/OpenAI/api-key"}: "secret-value",
		},
	}

	value, err := resolver.Resolve(context.Background(), "op", "op://Private/OpenAI/api-key")
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if value != "secret-value" {
		t.Fatalf("Resolve value = %q, want %q", value, "secret-value")
	}
}
