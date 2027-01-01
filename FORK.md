# Fork maintenance guide

Personal fork of headscale. `origin` = `k3k8/headscale` (ours),
`upstream` = `juanfont/headscale`.

> `upstream` is fetch-only: its push URL is set to `no_push` so a stray
> `git push` cannot reach juanfont/headscale. Re-apply with
> `git remote set-url --push upstream no_push` if you ever recreate it.

> **Base is `upstream/main`, which is 0.30.0 development, not a release.**
> Releases live on `release-branch/0.NN`; release tags such as `v0.29.5`
> are not ancestors of `main`. 0.30.0 removes the gRPC API, changes API
> errors to RFC 7807 and changes `--output json` shape. Since the January
> 2027 follow it also renames CLI commands and configuration keys, refuses a
> file with a removed or unknown key, and deprecates `/api/v1` (removed in
> 0.33). Check dependent tooling before deploying, and run
> `headscale check all <config.yaml>` with the new binary first.

## Branch structure

```
main                     ← deployable: upstream + the two branches below
feat/ios-device-hostname ← name iOS nodes after their device model
feat/k3k8-ci             ← workflow selection for the fork
```

Feature branches are rebased onto `upstream/main` and merged into `main`
with `--no-ff`, so `main` is the only branch to deploy from. The config
reload work and the docs sit directly on `main`, after the merges.

## What this fork changes

Deliberately small. Everything else was upstreamed or fixed independently
by upstream — see "History" below before adding anything here.

| Area          | Files                                                               | Why                                                                                                                                                                                                    |
| ------------- | ------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| iOS naming    | `util/apple_devices.go`, `state/state.go`, `db/node.go`             | iOS reports `localhost` for every device, so several iPhones become localhost, localhost-1, localhost-2. `Hostinfo.DeviceModel` carries the real identity and upstream only uses it for log redaction. |
| Config reload | `config_reload.go`, `types/config_reload.go`, `serve.go`, `oidc.go` | Upstream reloads the ACL policy and the TLS certificate, so `dns` and `oidc.allowed_*` edits silently did nothing until a restart. See below.                                                          |
| CI            | `.github/workflows/`                                                | Upstream-only workflows removed; `k3k8-build.yml` added.                                                                                                                                               |

### The iOS patch in one paragraph

`util.GivenNameFromHostinfo(hostname, hi)` is `dnsname.SanitizeHostname`
except that a hostname carrying no device information is replaced by the
device model. It is applied wherever a GivenName is derived: registration
in `state.go` and `db/node.go`, the reset in `PatchNode`, and
`setHostname`, which relogins and map requests share. A browser login
brings no device model, because upstream keeps only the hostname, the OS and
the requested tags of a pending registration, so a new iOS node is
`localhost` until its first map request. `setHostname` therefore follows the
model as well as the hostname, and `UpdateNodeFromMapRequest` then sends the
node to its peers; `reloginChanged` does for a relogin whose auth key request
brings a new model. `isAutoDerivedGivenName` takes the Hostinfo too and is
evaluated _before_ Hostinfo is overwritten — an iOS node legitimately has
GivenName `iphone-15-pro` while its Hostname stays `localhost`, and
comparing against `SanitizeHostname` alone misreads that as an admin
rename.

`TestGivenNameFromHostinfoMatchesSanitize` pins the contract that
non-generic hostnames pass through untouched, so upstream changes to
`SanitizeHostname` keep flowing through.

### The config reload patch in one paragraph

Upstream's SIGHUP handler reloads the ACL policy and the TLS certificate, so
a management UI that writes `config.yaml` reports success while the tailnet
keeps serving the configuration the process started with. `reloadConfig`
reads the file again on SIGHUP and, when `config_watch` is true, the
default, whenever it changes on disk, and puts `dns` and the
`oidc.allowed_*` lists in force. It loads and validates the file exactly as
startup does, so a file headscale would not start with changes nothing.
`Config.Running()` is the configuration in force, an immutable snapshot: read
it, not `h.cfg`, for anything in those two sections. `dns.base_domain`,
`dns.extra_records_path`, `dns.certificates` and `dns.challenge` keep their
startup values, because node FQDNs, a file watcher and the ACME challenge
provider are built on them; the log names each one that changed. Logins stay
with the provider of startup too, so while the file has another `oidc.issuer`
or `oidc.client_id`, or none, the running `oidc.allowed_*` lists stay:
otherwise removing the `oidc` section would let in everybody that provider
knows until the restart. Everything else in the file still requires a restart.

Upstream's lists only change with a restart, which also forgets the logins
waiting on their confirmation page. Here they outlive a reload, so the page and
its button check the login's claims against the lists in force again
(`confirmingUser` in `oidc.go`).

Replace the file whole, by renaming a new one over it, as a ConfigMap does.
Written in place it can be read half done, and a YAML file cut short is often
still valid: without its last lines, an `oidc.allowed_*` list may be empty and
admit everybody until the rest is read.

The watch is upstream's `util.WatchFile`, which follows the `..data` symlink
swap of a Kubernetes ConfigMap. It watches directories, not the file, so a
`config.yaml` bind-mounted into a container by itself is not seen: mount its
directory.

`config_watch` is a configuration key like any other: after changing its
comment in `types/config.go`, run `make generate`.

## Tracking upstream

**Check upstream first.** Before writing any patch, look at how upstream
handles the area today. In April 2026 four local patches were written for
problems upstream fixed within days, and one (`autogroup:internet`) was
reinvented three months after upstream had already shipped the fix.

```bash
git fetch upstream
git log --oneline main..upstream/main               # how far behind?
git diff --stat main...upstream/main -- hscontrol/  # did our files move?
```

If the area was restructured, prefer re-applying the patch onto the new
upstream code over rebasing — a rebase against a subsystem rewrite
produces conflicts against functions that no longer exist.

Do not `git rebase upstream/main` on `main` itself: that flattens the two
merges and replays the feature commits linearly, so merging the branches
again would duplicate them. Rebuild `main` instead:

```bash
# 0. Tag the current state so the follow is reversible
git tag backup/pre-<yyyy-mm>-follow main

# 1. Replay each feature branch onto upstream
for b in feat/ios-device-hostname feat/k3k8-ci; do
  git checkout "$b" && git rebase upstream/main || break
done

# 2. Rebuild main on upstream: merge the branches, then replay the commits
#    made directly on main, minus anything upstream now covers
old_base=$(git merge-base main upstream/main)
git checkout -b follow/<yyyy-mm> upstream/main
git merge --no-ff feat/ios-device-hostname
git merge --no-ff feat/k3k8-ci
git log --reverse --no-merges --first-parent --oneline "$old_base"..main
git cherry-pick <those commits>

# 3. Verify (needs the nix shell: servertest wants tscli and tofu).
#    mise exports GOROOT, which overrides the nix toolchain; unset it.
#    servertest takes ~25 min here (TestHAProberProperty alone ~20 min, the
#    same on pristine upstream), past go test's default 10m timeout.
#    Not as root, nor in a user namespace that maps you to root: the
#    PostgreSQL tests run initdb, which refuses it.
env -u GOROOT nix develop --command go test -timeout=40m ./...
env -u GOROOT nix develop --command \
  golangci-lint run --new-from-rev=upstream/main --timeout=10m ./...

# 4. Move main and push. main was rewritten, so this is a force push
git branch -f main follow/<yyyy-mm>
git push --force-with-lease origin main feat/ios-device-hostname feat/k3k8-ci
```

Upstream adds workflows from time to time. They arrive as new files, not
conflicts, so check `.github/workflows/` after step 1 and delete anything
outside the fork's set (`build`, `check-generated`, `nix-checks`,
`servertest`, `k3k8-build`) in `feat/k3k8-ci`. Then give `k3k8-build.yml` the
action versions the kept workflows use and rebuild `actions.lock`, which
`check-generated` verifies:

```bash
GH_TOKEN=$(gh auth token) env -u GOROOT nix develop --command \
  gh-actions-lock --no-interactive
```

Compare the security fixes of the newest `0.NN` patch releases with `main`
too. They are made on the release branch and on `main` separately, under the
same commit subject most of the time.

## Building and deploying

```bash
# A tag triggers the k3k8 Build workflow → ghcr.io/k3k8/headscale:<tag>
git tag v0.29.3-k3k8.2
git push origin refs/tags/v0.29.3-k3k8.2

# On the server
docker pull ghcr.io/k3k8/headscale:v0.29.3-k3k8.2
```

Tag convention: `v{upstream_version}-k3k8.{patch}`.

> Push tags **individually** (`git push origin refs/tags/<tag>`), not with
> `--tags`. GitHub does not fire workflows when many tags arrive at once,
> which is why the first fork push produced no build.

## Adding more Apple device models

Edit `hscontrol/util/apple_devices.go` — one entry per model identifier.

```go
var appleModelNames = map[string]string{
    "iPhone16,1": "iphone-15-pro",
    "iPhone18,5": "iphone-18",  // ← add here
}
```

Sources: <https://theapplewiki.com/wiki/Models>, <https://appledb.dev>

## History

| Follow     | Base                                    | Upstream commits taken |
| ---------- | --------------------------------------- | ---------------------- |
| 2026-10    | `cc66979b1` (2026-10-20)                |                        |
| 2027-01-01 | `fe073de1c` (2026-12-29, 0.30.0-beta.1) | 1117                   |

Patches that used to live here and why they are gone. Kept so the same
work is not done twice.

| Patch                                     | Fate                                                                                                                                                                                                                                                 |
| ----------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| macOS hostname sanitisation               | Upstream `d6dfdc10` (2026-04-17) routed hostname handling through `dnsname.SanitizeHostname`, which produces the same result. Fixes #3188, #2926, #2343, #2762, #2449.                                                                               |
| `invalid-<random>` replacement avoidance  | Same commit removed the `invalid-` fallback entirely.                                                                                                                                                                                                |
| Sequential duplicate naming               | Upstream `a2c3ac09` (2026-04-17) added the same `base-1`, `base-2` collision bump in NodeStore.                                                                                                                                                      |
| Numeric capver sort                       | Upstream `fd51ec70` (2026-08-25) sorts minor versions numerically in `tools/capver`, the same fix as our `a158c699`. Dropped in the October 2026 follow.                                                                                             |
| `autogroup:internet` exit node visibility | Upstream `c7a0ca70` (#3212, 2026-04-28) fixed it via `DestsIsTheInternet()` + `IsExitNode()` — cleaner than expanding 48 internet prefixes into the matcher set, and without the side effect of surfacing nodes that advertise public subnet routes. |
| Own config file watcher                   | Replaced by upstream's `util.WatchFile` in the January 2027 follow. Upstream wrote it for the policy file; it handles the same ConfigMap swap and serialises its calls.                                                                              |
| viper reload of the config                | Upstream replaced viper with its own strict loader (`hscontrol/config`). `reloadConfig` is built on that; the lock around viper's global state is gone with it.                                                                                      |

Preserved at tags `backup/pre-v0.29-follow`, `backup/pre-v0.29-autogroup`
and `backup/pre-2026-10-follow` if the old implementations are ever needed.
