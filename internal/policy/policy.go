package policy

import (
	"fmt"
	"os"
	"strings"
)

type Owner string

const (
	OwnerUser    Owner = "user"
	OwnerService Owner = "service"
)

func ValidateCurrentHostPolicy(profileName string, owner Owner, hosts []string) error {
	hostname, err := os.Hostname()
	if err != nil {
		return fmt.Errorf("read current hostname: %w", err)
	}

	return ValidateHostPolicy(profileName, owner, hosts, hostname)
}

func ValidateHostPolicy(profileName string, owner Owner, hosts []string, currentHostname string) error {
	hostname := NormalizeHostname(currentHostname)
	if hostname == "" {
		return fmt.Errorf("current hostname is empty")
	}

	allowedHosts := normalizedHosts(hosts)
	switch owner {
	case OwnerUser:
	case OwnerService:
	default:
		return fmt.Errorf("profile %q has invalid owner %q", profileName, owner)
	}

	if len(hosts) > 0 && len(allowedHosts) == 0 {
		return fmt.Errorf("profile %q declares hosts but none are valid", profileName)
	}
	if len(allowedHosts) == 0 {
		return fmt.Errorf("profile %q must declare allowed hosts", profileName)
	}

	if len(allowedHosts) > 0 && !hostnameMatchesNormalized(hostname, allowedHosts) {
		return fmt.Errorf("profile %q is not allowed on host %q; allowed hosts: %s", profileName, hostname, strings.Join(allowedHosts, ", "))
	}

	return nil
}

func HostnameMatches(currentHostname string, hosts []string) bool {
	return hostnameMatchesNormalized(currentHostname, normalizedHosts(hosts))
}

func hostnameMatchesNormalized(currentHostname string, hosts []string) bool {
	candidates := hostnameCandidates(currentHostname)
	if len(candidates) == 0 {
		return false
	}

	for _, host := range hosts {
		for _, candidate := range candidates {
			if host == candidate {
				return true
			}
		}
	}

	return false
}

func NormalizeHostname(hostname string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(hostname)), ".")
}

func hostnameCandidates(hostname string) []string {
	normalized := NormalizeHostname(hostname)
	if normalized == "" {
		return nil
	}

	short, _, hasDomain := strings.Cut(normalized, ".")
	if !hasDomain || short == "" || short == normalized {
		return []string{normalized}
	}

	return []string{normalized, short}
}

func normalizedHosts(hosts []string) []string {
	normalized := make([]string, 0, len(hosts))
	seen := make(map[string]struct{}, len(hosts))

	for _, host := range hosts {
		host = NormalizeHostname(host)
		if host == "" {
			continue
		}
		if _, ok := seen[host]; ok {
			continue
		}

		normalized = append(normalized, host)
		seen[host] = struct{}{}
	}

	return normalized
}
