package hscontrol

import (
	"context"
	"os"
	"sync"

	"github.com/juanfont/headscale/hscontrol/config"
	"github.com/juanfont/headscale/hscontrol/types/change"
	"github.com/juanfont/headscale/hscontrol/util"
	"github.com/rs/zerolog/log"
)

// startConfigWatch reloads the configuration file when it is saved, so an
// edit, or a Kubernetes ConfigMap's new revision, is in force without a
// signal. Without a watch headscale runs on and SIGHUP still reloads. The
// returned stop ends the watch and waits for it: a reload calls Change.
func (h *Headscale) startConfigWatch(ctx context.Context) func() {
	if h.configFile == "" || !h.cfg.WatchConfig {
		return func() {}
	}

	ctx, cancel := context.WithCancel(ctx)

	// No last content: the first read reloads, so an edit made since startup
	// read the file is not lost. Without one it changes nothing.
	wait, err := util.WatchFile(ctx, h.configFile, nil, h.reloadConfig)
	if err != nil {
		cancel()
		log.Error().Err(err).
			Msg("watching the configuration file failed, send SIGHUP to reload it")

		return func() {}
	}

	return sync.OnceFunc(func() {
		cancel()
		wait()
	})
}

// reloadConfig reads the configuration file again and puts in force what
// [types.Config.Reloaded] takes from it. A file headscale would not start
// with is logged and changes nothing.
func (h *Headscale) reloadConfig() {
	if h.configFile == "" {
		return
	}

	h.reloadMu.Lock()
	defer h.reloadMu.Unlock()

	l, err := config.LoadFile(h.configFile, os.Environ())
	if err == nil {
		err = config.Validate(l.Config)
	}

	if err != nil {
		LogWarnings(l.Warnings)
		log.Error().Err(err).
			Msg("reloading the configuration file failed, the running configuration stays")

		return
	}

	next, kept := h.cfg.Reloaded(l.Config)
	for _, key := range kept {
		log.Warn().Str("key", key).
			Msg("a changed configuration key needs a restart, the running value stays")
	}

	// The file is valid, but its keys may not fit the ones that stay.
	err = config.Validate(next)
	if err != nil {
		log.Error().Err(err).
			Msg("the configuration file needs a restart, the running configuration stays")

		return
	}

	dns, allowed := h.cfg.Reload(next)
	if dns || allowed {
		LogWarnings(l.Warnings)
		LogWarnings(config.Warnings(next))
	}

	if allowed {
		log.Info().
			Int("domains", len(next.OIDC.AllowedDomains)).
			Int("emails", len(next.OIDC.AllowedEmails)).
			Int("groups", len(next.OIDC.AllowedGroups)).
			Msg("OIDC allow-lists reloaded")
	}

	if !dns {
		log.Debug().Msg("DNS configuration unchanged, not notifying nodes")

		return
	}

	log.Info().Msg("DNS configuration reloaded")
	h.state.WarnNodesHoldingExtraRecords()
	h.Change(change.DNSConfig())
}
