package hscontrol

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/juanfont/headscale/hscontrol/config"
	"github.com/juanfont/headscale/hscontrol/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/tailcfg"
)

const reloadTestDNS = `
dns:
  magic_dns: true
  base_domain: tailnet.example.com
  nameservers:
    global: [192.0.2.1]
`

// reloadTestConfig is a configuration file that needs nothing outside dir.
func reloadTestConfig(dir, sections string) []byte {
	const base = `
server_url: https://headscale.example.com
listen_addr: 127.0.0.1:0
unix_socket: %[1]s/s
noise:
  private_key_path: %[1]s/noise.key
database:
  sqlite:
    path: %[1]s/db.sqlite
policy:
  mode: database
%[2]s`

	return fmt.Appendf(nil, base, dir, sections)
}

// reloadTestApp is a server started from a configuration file with sections,
// and a func that saves the file with others.
func reloadTestApp(t *testing.T, sections string) (*Headscale, func(string)) {
	t.Helper()

	dir := t.TempDir()
	file := filepath.Join(dir, "config.yaml")
	save := func(sections string) {
		t.Helper()
		require.NoError(t, os.WriteFile(file, reloadTestConfig(dir, sections), 0o600))
	}

	save(sections)

	l, err := config.LoadFile(file, nil)
	require.NoError(t, err)

	app, err := NewHeadscale(t.Context(), l.Config)
	require.NoError(t, err)
	t.Cleanup(func() { _ = app.state.Close() })

	app.configFile = l.File
	app.StartBatcherForTest(t)

	return app, save
}

func globalResolvers(app *Headscale) []string {
	resolvers := app.cfg.CloneTailcfgDNSConfig().Resolvers

	addrs := make([]string, 0, len(resolvers))
	for _, r := range resolvers {
		addrs = append(addrs, r.Addr)
	}

	return addrs
}

func TestReloadConfigDNS(t *testing.T) {
	app, save := reloadTestApp(t, reloadTestDNS)
	require.Equal(t, []string{"192.0.2.1"}, globalResolvers(app))

	save(`
dns:
  base_domain: tailnet.example.com
  search_domains: [corp.example.com]
  nameservers:
    global: [192.0.2.2]
    split:
      corp.example.com: [192.0.2.53]
  extra_records:
    - {name: Grafana.tailnet.example.com, type: A, value: 100.64.0.3}
`)
	app.reloadConfig()

	got := app.cfg.CloneTailcfgDNSConfig()
	assert.Equal(t, []string{"192.0.2.2"}, globalResolvers(app))
	assert.Equal(t, []string{"tailnet.example.com", "corp.example.com"}, got.Domains)
	assert.Equal(t, "192.0.2.53", got.Routes["corp.example.com"][0].Addr)
	assert.Equal(t, "grafana.tailnet.example.com", got.ExtraRecords[0].Name)
	assert.True(t, app.cfg.HasExtraRecord("grafana.tailnet.example.com"))
	assert.Equal(
		t,
		[]string{"192.0.2.2"},
		app.cfg.Running().DNSConfig.Nameservers.Global,
		"the running configuration, which /debug/config and API v0 print",
	)
}

// TestReloadConfigOIDC: a user taken off the list must be refused at the next
// login.
func TestReloadConfigOIDC(t *testing.T) {
	app, save := reloadTestApp(t, reloadTestDNS+`
oidc:
  allowed_emails: [alice@example.com, bob@example.com]
`)
	bob := &types.OIDCClaims{Email: "bob@example.com", EmailVerified: true}
	require.NoError(t, doOIDCAuthorization(&app.cfg.Running().OIDC, bob))

	save(reloadTestDNS + `
oidc:
  allowed_emails: [alice@example.com]
`)
	app.reloadConfig()
	require.Error(t, doOIDCAuthorization(&app.cfg.Running().OIDC, bob))

	save(reloadTestDNS + `
oidc:
  allowed_domains: [example.com]
  allowed_groups: [staff]
`)
	app.reloadConfig()

	oidc := app.cfg.Running().OIDC
	assert.Empty(t, oidc.AllowedEmails)
	assert.Equal(t, []string{"example.com"}, oidc.AllowedDomains)
	assert.Equal(t, []string{"staff"}, oidc.AllowedGroups)
}

// TestReloadConfigKeepsListsOfTheRunningProvider: logins go to the issuer and
// client of startup until a restart, so a file without them, or with others,
// must not let in everybody they know.
func TestReloadConfigKeepsListsOfTheRunningProvider(t *testing.T) {
	const (
		issuer = "https://idp.example.com"
		lists  = "  allowed_domains: [example.com]\n" +
			"  allowed_emails: [alice@example.com]\n  allowed_groups: [staff]\n"
	)

	oidc := func(issuer, client, lists string) string {
		return reloadTestDNS + "oidc:\n  issuer: " + issuer + "\n  client_id: " +
			client + "\n  client_secret: secret\n" + lists
	}

	// Set after startup, which would contact the provider.
	app, save := reloadTestApp(t, reloadTestDNS)
	app.cfg.OIDC.Issuer = issuer
	app.cfg.OIDC.ClientID = "headscale"
	app.cfg.OIDC.ClientSecret = "secret"
	app.cfg.OIDC.AllowedDomains = []string{"example.com"}
	app.cfg.OIDC.AllowedEmails = []string{"alice@example.com"}
	app.cfg.OIDC.AllowedGroups = []string{"staff"}
	before := app.cfg.OIDC

	both := []string{"oidc.issuer", "oidc.client_id"}

	for name, tt := range map[string]struct {
		sections string
		kept     []string
	}{
		"no oidc section": {
			sections: reloadTestDNS,
			kept:     both,
		},
		"no issuer": {
			sections: reloadTestDNS + "oidc:\n" + lists,
			kept:     both,
		},
		"another issuer": {
			sections: oidc("https://other.example.com", "headscale", "  allowed_groups: [all]\n"),
			kept:     both[:1],
		},
		"another client": {
			sections: oidc(issuer, "other", ""),
			kept:     both[1:],
		},
	} {
		t.Run(name, func(t *testing.T) {
			save(tt.sections)

			l, err := config.LoadFile(app.configFile, nil)
			require.NoError(t, err)

			_, kept := app.cfg.Reloaded(l.Config)
			assert.Equal(t, tt.kept, kept)

			app.reloadConfig()
			assert.Equal(t, before, app.cfg.Running().OIDC)
		})
	}

	// With those of startup back, the lists follow the file again, to none as
	// well.
	save(oidc(issuer, "headscale", ""))
	app.reloadConfig()

	running := app.cfg.Running().OIDC
	assert.Empty(t, running.AllowedDomains)
	assert.Empty(t, running.AllowedEmails)
	assert.Empty(t, running.AllowedGroups)
}

// TestReloadConfigKeepsStartupKeys: what startup built on stays, the rest of
// the same save applies.
func TestReloadConfigKeepsStartupKeys(t *testing.T) {
	app, save := reloadTestApp(t, reloadTestDNS)

	save(`
server_url: https://other.example.com
dns:
  base_domain: new.example.com
  extra_records_path: /nowhere/records.json
  nameservers:
    global: [192.0.2.2]
  challenge:
    propagation_timeout: 7m
`)
	// A second server_url is a duplicate key: refused whole.
	app.reloadConfig()
	require.Equal(t, []string{"192.0.2.1"}, globalResolvers(app))

	save(`
node:
  expiry: 1h
dns:
  base_domain: new.example.com
  extra_records_path: /nowhere/records.json
  nameservers:
    global: [192.0.2.2]
  challenge:
    propagation_timeout: 7m
`)
	app.reloadConfig()

	running := app.cfg.Running()
	assert.Equal(t, []string{"192.0.2.2"}, globalResolvers(app))
	assert.Equal(t, "tailnet.example.com", running.DNSConfig.BaseDomain)
	assert.Empty(t, running.DNSConfig.ExtraRecordsPath)
	assert.Equal(t, 2*time.Minute, running.DNSConfig.Challenge.PropagationTimeout)
	assert.Zero(t, running.Node.Expiry, "keys outside the reloaded sections")
}

func TestReloadConfigRefusesAFileThatWouldNotStart(t *testing.T) {
	tests := map[string]string{
		"syntax":        "dns: [",
		"unknown key":   "dns:\n  nameserver: {global: [192.0.2.2]}\n",
		"removed key":   "dns:\n  nameservers: {global: [192.0.2.2]}\ndisable_check_updates: true\n",
		"invalid value": "dns:\n  base_domain: example.com\n  nameservers: {global: [192.0.2.2]}\n",
	}

	for name, sections := range tests {
		t.Run(name, func(t *testing.T) {
			app, save := reloadTestApp(t, reloadTestDNS)
			before := app.cfg.CloneTailcfgDNSConfig()

			save(sections)
			app.reloadConfig()

			assert.Equal(t, before, app.cfg.CloneTailcfgDNSConfig())
			assert.Same(t, app.cfg, app.cfg.Running())
		})
	}

	t.Run("empty, then gone", func(t *testing.T) {
		app, _ := reloadTestApp(t, reloadTestDNS)

		require.NoError(t, os.Truncate(app.configFile, 0))
		app.reloadConfig()
		require.Equal(t, []string{"192.0.2.1"}, globalResolvers(app))

		require.NoError(t, os.Remove(app.configFile))
		app.reloadConfig()
		require.Equal(t, []string{"192.0.2.1"}, globalResolvers(app))
	})

	// The file alone is valid; with the base domain that stays it is not.
	t.Run("does not fit a key that stays", func(t *testing.T) {
		app, save := reloadTestApp(t, "dns:\n  magic_dns: false\n  base_domain: \"\"\n")

		save(reloadTestDNS)
		app.reloadConfig()

		assert.False(t, app.cfg.CloneTailcfgDNSConfig().Proxied)
		assert.Empty(t, globalResolvers(app))
	})
}

// TestReloadConfigKeepsWatchedExtraRecords: the records come from their own
// file, so a reload prepared before that file changed must not undo it.
func TestReloadConfigKeepsWatchedExtraRecords(t *testing.T) {
	records := filepath.Join(t.TempDir(), "records.json")
	require.NoError(t, os.WriteFile(records, []byte("[]"), 0o600))

	path := fmt.Sprintf("  extra_records_path: %s\n", records)
	app, save := reloadTestApp(t, reloadTestDNS+path)

	save(
		"dns:\n  base_domain: tailnet.example.com\n  nameservers: {global: [192.0.2.2]}\n" + path,
	)

	l, err := config.LoadFile(app.configFile, nil)
	require.NoError(t, err)

	next, kept := app.cfg.Reloaded(l.Config)
	require.Empty(t, kept)

	want := []tailcfg.DNSRecord{
		{Name: "nas.tailnet.example.com", Type: "A", Value: "100.64.0.9"},
	}
	app.cfg.SetExtraRecords(want)

	dns, allowed := app.cfg.Reload(next)
	require.True(t, dns)
	require.False(t, allowed)
	require.Equal(t, []string{"192.0.2.2"}, globalResolvers(app))
	require.Equal(t, want, app.cfg.CloneTailcfgDNSConfig().ExtraRecords)
}

// TestReloadConfigConcurrently gives the race detector every reader and
// writer of the running configuration at once.
func TestReloadConfigConcurrently(t *testing.T) {
	app, save := reloadTestApp(t, reloadTestDNS)

	save(
		"dns:\n  base_domain: tailnet.example.com\n  nameservers: {global: [192.0.2.2]}\n",
	)

	var wg sync.WaitGroup

	for _, f := range []func(){
		app.reloadConfig,
		app.reloadConfig,
		func() { app.cfg.SetExtraRecords(nil) },
		func() { _ = app.cfg.CloneTailcfgDNSConfig() },
		func() { _, _ = config.Marshal(app.cfg.Running(), ".json") },
		func() {
			_ = doOIDCAuthorization(&app.cfg.Running().OIDC, &types.OIDCClaims{})
		},
	} {
		wg.Go(func() {
			for range 20 {
				f()
			}
		})
	}

	wg.Wait()
	require.Equal(t, []string{"192.0.2.2"}, globalResolvers(app))
}

// TestConfigWatchFollowsAConfigMap publishes a new revision as kubelet does:
// config.yaml is a link into ..data, itself a link that a rename swaps.
func TestConfigWatchFollowsAConfigMap(t *testing.T) {
	app, _ := reloadTestApp(t, reloadTestDNS)
	state, mount := filepath.Dir(app.configFile), t.TempDir()

	publish := func(rev, sections string) {
		t.Helper()

		dir := filepath.Join(mount, rev)
		require.NoError(t, os.Mkdir(dir, 0o755))
		require.NoError(t, os.WriteFile(
			filepath.Join(dir, "config.yaml"),
			reloadTestConfig(state, sections),
			0o600,
		))

		tmp := filepath.Join(mount, "..data_tmp")
		require.NoError(t, os.Symlink(rev, tmp))
		require.NoError(t, os.Rename(tmp, filepath.Join(mount, "..data")))
	}

	publish("..rev1", reloadTestDNS)

	app.configFile = filepath.Join(mount, "config.yaml")
	require.NoError(t, os.Symlink("..data/config.yaml", app.configFile))

	t.Cleanup(app.startConfigWatch(t.Context()))

	for i, rev := range []string{"..rev2", "..rev3"} {
		ns := fmt.Sprintf("192.0.2.%d", 10+i)
		publish(
			rev,
			"dns:\n  base_domain: tailnet.example.com\n  nameservers: {global: ["+ns+"]}\n",
		)
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			assert.Equal(c, []string{ns}, globalResolvers(app))
		}, 10*time.Second, 50*time.Millisecond)
	}
}

func TestConfigWatchIsOptional(t *testing.T) {
	app, save := reloadTestApp(t, reloadTestDNS+"config_watch: false\n")

	stop := app.startConfigWatch(t.Context())
	defer stop()

	save(
		"config_watch: false\ndns:\n  base_domain: tailnet.example.com\n  nameservers: {global: [192.0.2.2]}\n",
	)
	// Longer than the watch lets a file settle.
	require.Never(t, func() bool {
		return globalResolvers(app)[0] != "192.0.2.1"
	}, 1500*time.Millisecond, 50*time.Millisecond)

	app.reloadConfig()
	require.Equal(t, []string{"192.0.2.2"}, globalResolvers(app))
}
