package types

import (
	"reflect"
	"slices"
)

// Running returns the configuration in force: c, or what the last
// [Config.Reload] made of it. Neither changes again, so read it only. Safe for
// concurrent use with [Config.Reload].
func (c *Config) Running() *Config {
	if c.dns == nil {
		return c
	}

	c.dns.mu.RLock()
	defer c.dns.mu.RUnlock()

	if c.dns.running == nil {
		return c
	}

	return c.dns.running
}

// Reloaded returns the configuration a reload of file leads to: the running
// one with the dns section and the oidc.allowed_* lists of file. Of the dns
// section it keeps what startup built on, and names those keys that file
// changes:
//
//   - dns.base_domain is in the name of every node.
//   - dns.extra_records_path is watched from startup on.
//   - dns.certificates and dns.challenge built the provider that answers ACME
//     challenges.
//
// Logins go to the oidc.issuer and oidc.client_id of startup, and the lists
// limit who of theirs gets in. A file with others, or without, has no lists for
// them: the running ones stay, and those two keys are named as well.
func (c *Config) Reloaded(file *Config) (*Config, []string) {
	running := c.Running()

	next := *running
	next.DNSConfig = file.DNSConfig

	var kept []string

	keep := func(key string, same bool) {
		if !same {
			kept = append(kept, key)
		}
	}

	was, now := running.DNSConfig, &next.DNSConfig

	keep("dns.base_domain", was.BaseDomain == now.BaseDomain)
	now.BaseDomain = was.BaseDomain

	keep("dns.extra_records_path", was.ExtraRecordsPath == now.ExtraRecordsPath)
	now.ExtraRecordsPath = was.ExtraRecordsPath

	keep("dns.certificates", was.Certificates == now.Certificates)
	now.Certificates = was.Certificates

	keep("dns.challenge", reflect.DeepEqual(was.Challenge, now.Challenge))
	now.Challenge = was.Challenge

	sameIssuer := running.OIDC.Issuer == file.OIDC.Issuer
	keep("oidc.issuer", sameIssuer)

	sameClient := running.OIDC.ClientID == file.OIDC.ClientID
	keep("oidc.client_id", sameClient)

	if sameIssuer && sameClient {
		next.OIDC.AllowedDomains = file.OIDC.AllowedDomains
		next.OIDC.AllowedEmails = file.OIDC.AllowedEmails
		next.OIDC.AllowedGroups = file.OIDC.AllowedGroups
	}

	return &next, kept
}

// Reload puts next, from [Config.Reloaded], in force, and reports whether the
// DNS config of clients and whether the oidc.allowed_* lists changed. It does
// nothing before [Config.StartDNS]. Safe for concurrent use with every reader
// of the running configuration and with [Config.SetExtraRecords].
func (c *Config) Reload(next *Config) (bool, bool) {
	was := c.Running().OIDC
	allowed := !slices.Equal(was.AllowedDomains, next.OIDC.AllowedDomains) ||
		!slices.Equal(was.AllowedEmails, next.OIDC.AllowedEmails) ||
		!slices.Equal(was.AllowedGroups, next.OIDC.AllowedGroups)

	if c.dns == nil {
		return false, false
	}

	c.dns.mu.Lock()
	defer c.dns.mu.Unlock()

	c.dns.running = next

	dns := next.TailcfgDNSConfig()
	if next.DNSConfig.ExtraRecordsPath != "" {
		// The watcher of that file owns the records. Taken under the lock,
		// so records it replaces meanwhile are never undone.
		dns.ExtraRecords = c.dns.dns.ExtraRecords
	}

	if reflect.DeepEqual(c.dns.dns, dns) {
		return false, allowed
	}

	c.dns.dns = dns

	return true, allowed
}
