package policy

import (
	"strings"
	"testing"
)

func TestValidateHostPolicy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		profileName string
		owner       Owner
		hosts       []string
		hostname    string
		wantErr     string
	}{
		{
			name:        "user profile allows exact declared host",
			profileName: "personal",
			owner:       OwnerUser,
			hosts:       []string{"macbook"},
			hostname:    "macbook",
		},
		{
			name:        "user profile allows current host short name",
			profileName: "personal",
			owner:       OwnerUser,
			hosts:       []string{"macbook"},
			hostname:    "macbook.local",
		},
		{
			name:        "user profile without hosts is rejected",
			profileName: "personal",
			owner:       OwnerUser,
			hostname:    "macbook",
			wantErr:     `profile "personal" must declare allowed hosts`,
		},
		{
			name:        "user profile rejects undeclared current host",
			profileName: "personal",
			owner:       OwnerUser,
			hosts:       []string{"macbook"},
			hostname:    "senna",
			wantErr:     `profile "personal" is not allowed on host "senna"`,
		},
		{
			name:        "service profile without hosts is rejected",
			profileName: "paperclip",
			owner:       OwnerService,
			hostname:    "senna",
			wantErr:     `profile "paperclip" must declare allowed hosts`,
		},
		{
			name:        "service profile allows declared host",
			profileName: "paperclip",
			owner:       OwnerService,
			hosts:       []string{"senna"},
			hostname:    "senna.local",
		},
		{
			name:        "service profile rejects undeclared current host when hosts declared",
			profileName: "paperclip",
			owner:       OwnerService,
			hosts:       []string{"senna"},
			hostname:    "macbook",
			wantErr:     `profile "paperclip" is not allowed on host "macbook"`,
		},
		{
			name:        "service profile rejects declared hosts with no usable names",
			profileName: "paperclip",
			owner:       OwnerService,
			hosts:       []string{" "},
			hostname:    "senna",
			wantErr:     `profile "paperclip" declares hosts but none are valid`,
		},
		{
			name:        "unknown owner is rejected",
			profileName: "personal",
			owner:       Owner("team"),
			hostname:    "macbook",
			wantErr:     `profile "personal" has invalid owner "team"`,
		},
		{
			name:        "blank hostname is rejected",
			profileName: "personal",
			owner:       OwnerUser,
			hosts:       []string{"macbook"},
			wantErr:     "current hostname is empty",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := ValidateHostPolicy(tt.profileName, tt.owner, tt.hosts, tt.hostname)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateHostPolicy() error = %v, want nil", err)
				}
				return
			}

			if err == nil {
				t.Fatalf("ValidateHostPolicy() error = nil, want %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ValidateHostPolicy() error = %q, want to contain %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestHostnameMatches(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		hostname string
		hosts    []string
		want     bool
	}{
		{
			name:     "exact match",
			hostname: "Senna",
			hosts:    []string{"senna"},
			want:     true,
		},
		{
			name:     "short current host matches allowlist",
			hostname: "morpheos-dev-senna.corp.example",
			hosts:    []string{"morpheos-dev-senna"},
			want:     true,
		},
		{
			name:     "trims allowlist host whitespace and trailing dot",
			hostname: "macbook",
			hosts:    []string{" MACBOOK. "},
			want:     true,
		},
		{
			name:     "does not match unrelated host",
			hostname: "macbook",
			hosts:    []string{"senna"},
			want:     false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := HostnameMatches(tt.hostname, tt.hosts)
			if got != tt.want {
				t.Fatalf("HostnameMatches(%q, %v) = %v, want %v", tt.hostname, tt.hosts, got, tt.want)
			}
		})
	}
}
