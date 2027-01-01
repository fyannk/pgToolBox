# Changelog

All notable changes to pgToolBox are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[semantic versioning](https://semver.org/). Before 1.0.0, and while the custom
resources are `v1alpha1`, a field can change between minor releases; every such
change is announced here. Pin an exact image tag, or better a digest, and read
the notes before upgrading.

## [Unreleased]

### Added

- **CloudNativePG 1.31**: the diagnostics catalog and the status tables are verified
  against 1.31.0 (and 1.30.3), so their checks apply to it and a healthy 1.31
  Cluster is no longer shown as a warning. New checks for what 1.31 reports: a
  replica that diverged from the primary's timeline, a lost primary with only
  diverged instances left, synchronous standbys not kept in another failure domain,
  and an isolated primary shutting itself down.

## [0.2.0] - 2026-11-25

### Added

- **The `pgtoolbox` command-line tool** (`pgtoolbox preview`, the offline change
  preview for CI) is shipped with every release: static `linux` and `darwin`
  binaries for `amd64` and `arm64` as `pgtoolbox-cli_<version>_<os>_<arch>.tar.gz`
  on the release page (listed in the signed `SHA256SUMS`, attested), and at
  `/pgtoolbox` in the console image.
- **Findings as metrics**: the console exports its diagnostics findings as
  `pgtoolbox_finding`, and the `pgtools` chart can ship the alerts on them as a
  PrometheusRule, labelled like CloudNativePG's.
- **An incident summary** of a Cluster as Markdown, with "Copy as Markdown" on its
  overview.
- **Promote readiness**: the promote dialog shows each target's Pod readiness,
  streaming state, lag, synchronous state and fencing, unknown where the console
  did not read it.

### Changed

- **`pgtools` chart: every entry of `pgadmin.servers` must name `caConfigMap` or
  `caSecret`.** The deprecated default, the derived `<cluster>-ca` Secret, is gone:
  it also holds `ca.key`, which can sign client certificates, and pgAdmin's Role let
  its Pod read it. An install or upgrade whose servers name neither is refused with
  the commands that make a ConfigMap holding only `ca.crt`; a `caSecret` you name
  works as before ([#114](https://github.com/fyannk/pgToolBox/issues/114)).
- **The operator runs MCP in its own one-replica Deployment**, `<console>-mcp`, as the
  team chart does. It no longer labels the Lease holder's Pod, and loses the
  cluster-wide `patch` on Pods and `list`/`watch` on Leases that needed.
- **On OpenShift, pgAdmin runs the cluster's own oauth-proxy image** (the
  `openshift/oauth-proxy` ImageStream) when no image is named
  ([#100](https://github.com/fyannk/pgToolBox/pull/100)).
- **Recent operations are rebuilt from the Cluster's objects** (Backups, restarts,
  reloads, restore drills and the primary changes observed) instead of one replica's
  memory.
- pgBackRest manifests the listing shows unchanged are reused between refreshes.

### Removed

- **The evidence agent's standalone viewer.** The agent is its only runtime: an empty
  `RUNTIME_MODE` selects it and any other value is refused.

### Fixed

- **The OLM catalog serves under any user.** The 0.1.0 catalog image crashed when
  it did not run as its own default user.
- The live streams send a heartbeat the browser can see, reopen with backoff, and
  return to live after a watch error.
- Instance rows, WAL receivers and absent Pods the console could not read are shown
  as unknown or stale, never as absent or healthy.
- Evidence: xz history files are decoded block by block and checked as liblzma does;
  an object read may take time in proportion to its size limit.
- A patch on an older release line moves neither `latest` nor the Latest badge, and
  does not republish the documentation site.

### Security

- pgAdmin's ServiceAccount never reads a Cluster's CA Secret: the operator copies only
  the parsed certificates of `ca.crt` into the offer.
- A `PgAccessRequest` ignores the `reconcile=skip` pause, and its grant is revoked as
  soon as it is deleted, even if a finalizer keeps the object.
- A full sign-in rate limiter evicts its oldest bucket and never resets the throttled
  ones ([#111](https://github.com/fyannk/pgToolBox/issues/111)).
- Redaction catches SQL passwords given as escape or Unicode strings, and SQL, libpq
  and URL passwords in payload text.
- The evidence agent refuses an xz history that declares a dictionary above 8 MiB, which
  could make it allocate up to 4 GiB.
- The console image's SBOM lists the npm packages of the embedded web interface.

## [0.1.0] - 2026-11-14

The first public release: a console, an optional operator and an evidence agent
for [CloudNativePG](https://cloudnative-pg.io) 1.30 and later, on Kubernetes and
OpenShift.

**Behind a proxy, name it:** the console reads `X-Forwarded-For` only from the addresses in
`console.trustedProxyCIDRs` (or `spec.exposure.trustedProxy.cidrs`). Without them it uses
the TCP peer, so on a default exposure every client has the ingress controller's address in
the per-address sign-in limits and the audit log. Set them to your ingress controller's
addresses.

### Added

- **The console**, installed once per team namespace by the `pgtools` chart or
  declared as a `PgToolBoxConsole`. It shows the CloudNativePG Clusters of the
  namespaces it watches: an overview with the sources and blind spots each verdict
  rests on, instances as the operator, the Pod and the instance's own `/pg/status`
  report them, replication and a failover rehearsal, storage with a forecast of
  when each volume fills, backups next to the repository evidence, diagnostics
  and triage, events, a revision history with structural diffs, an incident
  timeline, logs, metrics (built-in or from Prometheus), the declarative objects,
  the topology, and two Clusters side by side.
- **Authorization by the API server.** People sign in with OIDC, OpenShift OAuth
  or a pasted API-server token; every read is checked with a
  SelfSubjectAccessReview sent with the person's own token. The console stores
  no level, role or group of its own.
- **Four operations** (backup, reload, restart, promote), off unless enabled,
  each sent to the API server with the signed-in person's token, plus opt-in
  restore drills that restore the latest backup into a throwaway Cluster, check
  it and delete it.
- **Access requests** (`PgAccessRequest`): a person asks for a role in the
  console, someone who may grant it approves, and the grant is a RoleBinding the
  operator removes when the request expires or is revoked.
- **An MCP endpoint** (`/mcp`, off by default, read-only unless its write tools
  are enabled) that serves the same facts as the screens to AI agents, as the
  token's owner. One Pod serves it, the holder of the Lease `<console>-mcp`,
  behind the Service `<console>-mcp`; the exposure sends `/mcp`, `/oauth`,
  `/api/v1/session/grants` and `/logout` there (four more Routes on OpenShift).
  With the operator, every replica is a candidate and the operator labels the
  holder's Pod (it gains `patch` on Pods and `list`/`watch` on Leases); the team
  chart runs MCP in a one-replica `<fullname>-mcp` Deployment and its other
  replicas with `MCP_CANDIDATE=false`.
  The holder alone holds the grant index and writes it to the state ConfigMap,
  which the next holder loads before serving; another replica answers the MCP
  paths `503` with `Retry-After: 2`. A disconnection is refused at once and
  answered only once written (else `503` `urn:pgtoolbox:disconnection-unrecorded`);
  no disconnection waits on a read of the shared state, so there is no
  `disconnection-unconfirmed` answer.
- **A daily digest**, alerting rules and Grafana dashboards, the insight pack
  (PostgreSQL metrics from the instances' exporter), and OpenTelemetry tracing.
- **The operator** (optional), reconciling `PgAdmin` (one pgAdmin per team,
  registered against many Clusters, with libpq credential files written by a
  sidecar), `EvidenceAgent`, `PgToolBoxConsole` and `PgAccessRequest`, and honouring
  `PgAdminAccess` grants across namespaces. It never writes to a CloudNativePG
  `Cluster` and puts no secret material in status, events or logs.
- **The evidence agent**, a read-only reader of backup repositories: the Barman
  Cloud layout on S3, Azure Blob Storage and Google Cloud Storage, and the
  pgBackRest layout (repository format 5) for Clusters backed up through the
  Dalibo or Opera CNPG-I plugin. It reports what the repository actually holds,
  with conservative roll-ups, so the console can compare it with what
  CloudNativePG claims. It is the only component that holds object-store
  credentials.
- **Install paths**: the `pgtoolbox` chart (the operator and its CRDs), the
  `pgtools` chart (a team's console, evidence agents and pgAdmin, without the
  operator), kustomize, and an OLM bundle and catalog. With
  `operator.config.watchNamespaces`, the Helm chart binds the operator's
  namespaced rules (Secrets included) per namespace, keeping only cluster-scoped
  rules cluster-wide. Images for `linux/amd64`
  and `linux/arm64`: `ghcr.io/fyannk/pgtoolbox-operator`,
  `ghcr.io/fyannk/pgtoolbox-console` and `ghcr.io/fyannk/pgtoolbox-evidence-agent`.
  With `watchNamespaces` the operator also gets a name-scoped Role for its own
  ConfigMap and Secret, so it starts without its namespace listed; the cluster-wide
  role holds no `bind`; each mode has its own ClusterRoleBinding name, so `helm
  upgrade` can switch modes; a watched namespace deleted after install is left out
  at start and logged.
  The restore-drill delete guard exempts holders of `*` on restore drills in
  the Cluster's namespace (a namespaced Argo CD or OpenShift GitOps controller, a
  Flux tenant bound to cluster-admin); start-up reads have a 60 s deadline per step,
  a 401 at start fails it instead of leaving a namespace out, and
  `pgtoolbox_config_info` lists only the namespaces watched.
- The custom resources are `pgtoolbox.fyannk.dev/v1alpha1`.
- **Opening a pgAdmin** behind the OpenShift OAuth proxy takes the `connect`
  verb on `pgadmins/<name>` (granted by `pgtoolbox-console-operator` and by
  `admin`), not `get`, which OLM gives to every `view` user.
- **Release candidates** (`v0.1.0-rc.N`) publish end to end: the bundle, catalog
  and installer manifests are pinned by digest from the tree's core version, a
  pin that changes nothing fails the release, and `latest` moves only after the
  packages are verified public.
- **Release verification.** The notes of a release are its CHANGELOG section and a
  link to the commit log (the compare view, or the history for the first release),
  not the log pasted in; the OLM bundle and catalog
  images are scanned on every pull request and push, not first in the release; the
  release rehearsal pins the bundle and catalog on every run; after the release,
  `verify-release.yml` pulls every image and both charts with no
  credentials and verifies signatures and attestations. A failed candidate is
  superseded by the next one (`-rc.N+1`), never moved. The images are not claimed
  to be bit-for-bit reproducible. The catalog image builds opm and
  `grpc_health_probe` from source (opm v1.74.0) with the repository's Go and
  dependency versions, since the upstream opm image ships fixable high
  vulnerabilities.
- **Release gates that hold on every commit.** Merges made by auto-merge start no
  workflow of their own, so `automerge.yml` now dispatches the full `ci.yml` and
  `security.yml` on `main` for a commit that has no run (after the merge, and every
  30 minutes as a net); `make release-preflight TAG=vX.Y.Z` checks the dated
  CHANGELOG, the annotated tag and green `ci-ok` and `security-gate` on the tagged
  commit before the tag is pushed. A nested-module release is never marked latest, a
  release candidate never is either, and the product's stable release is. The
  signature and attestation check of each image is retried, and `npm ci` and `pnpm
  install` in the image build are retried. The envtest suites run on Kubernetes 1.35 and 1.36 in the
  nightly and dispatched runs (1.34 on every change). Dependabot proposes the
  Playwright npm packages as one group, and the e2e image moves with them.
- **The restore check without an evidence agent** reads the primary's last
  archived WAL time: "may well be possible" only while archiving is healthy, and
  "likely not in the repository" when it fails. With an agent, a time between
  its WAL frontier and its scan is unknown, not "not covered". Restore-check and
  recovery-window sentences are translated; the Overview shows the last archived
  WAL; the failover data-loss answer shows the age of its sweep and is unknown
  when the sweep is stale.
- **Backup cadence** is read with CloudNativePG's own cron parser (robfig/cron
  v1.2.0), so descriptors, `@every`, lists, ranges and day-restricted schedules
  are checked. On a CloudNativePG minor whose phase table was not verified, a
  healthy phase reads as a warning. Restore-drill pruning keeps the newest pass
  of a recreated Cluster.
- **Admission policy**: on create and on any change of its spec, a
  PgToolBoxConsole, PgAdmin or EvidenceAgent needs `get` on every Secret it
  references (an EvidenceAgent's `allowedSecrets` included), or on every Secret
  of the namespace past two references; metadata-only updates are not checked.
  A PgAdmin that offers same-namespace Cluster credentials or `configDatabase`
  needs `get` on the namespace's Secrets; `spec.prometheus.projectedToken` needs
  `create` on the console's `serviceaccounts/token`; any annotation on the
  exposure object or the Service of an exposed object needs `create` on the
  exposure kind. A kustomize component (`config/components/admission`) ships the same
  policies; OLM installs enforce the same rules through a validating webhook the
  operator serves (`--admission-webhook`, set by the CSV; OLM issues its
  certificate), proved equal to the policies by one shared table of cases. On OpenShift, pgAdmin's
  OAuth proxy sessions last one hour.
- **Recovery evidence follows `recovery_target_timeline 'latest'`** as PostgreSQL
  resolves it, in both formats: a missing middle history file, or an unreadable
  newest one, no longer reads as healthy coverage, and an off-target path names
  the timeline a restore must ask for. Snapshots carry `producer.features`; the
  console takes no coverage from an agent without `recovery-timeline-latest`, or
  whose timeline evidence is not healthy.
- **Client addresses behind a proxy**: `X-Forwarded-For` is read only from peers
  in `TRUSTED_PROXY_CIDRS`; hops without CIDRs ignore it, so a pod in the cluster
  cannot forge its address; neither the operator nor the chart trusts a peer you
  did not name. `spec.exposure.trustedProxy` sets hops and CIDRs, and
  an exposed console gets an ingress NetworkPolicy (by default behind a Route,
  with `spec.exposure.networkPolicy.from` behind an Ingress or Gateway), reported
  by the advisory `ExposureConfined` condition. MCP bearer reviews share the
  process-wide review budget, streams keep their feed through the shutdown
  drain, and the console warns at start about hops 0 behind a public URL.
- **Sign-in budgets behind a shared proxy address.** Behind a proxy declared
  without `TRUSTED_PROXY_CIDRS`, junk callbacks on self-started OIDC flows, junk
  pasted tokens, or floods of the MCP and OAuth endpoints no longer lock everyone
  out: sign-ins are bounded per replica instead of per shared address. The docs
  say what stays open after an access request expires (the console's caches, the pgAdmin session, open
  connections) and that the four-eyes check covers only the console's path.
- **Exposure confinement.** `ExposureConfined=False` with `ExposurePeersBroad`
  says a `from` peer admits (nearly) everyone. `networkPolicy.from` peers are checked by CEL and, on a Route, add to the
  OpenShift routers; the sample names ingress-nginx. The `pgtools` chart's
  policies admit host-network routers by their policy-group label. `PgAdmin`
  `spec.auth.openshiftOAuthProxy.sessionMaxAge` (5m to 12h, default 1h) sets the
  pgAdmin session lifetime.
  The operator probes an optional API that is not installed once at start-up, not once per watched namespace; a watched namespace whose administrator narrows the operator's Role is left out of the watch instead of turning optional features off for every namespace. The start-up steps share one 40 s budget and the manager's discovery requests time out after 10 s, so a slow or hung API server fails the start with a named error before the liveness kill.
  A namespace whose Role grants or refuses an optional API (Routes, HTTPRoutes, Poolers, Databases, DatabaseRoles, ObjectStore, Stanza, Archive) turns that feature on or off in that namespace only; it no longer drops other namespaces from the watch, or itself. New gauges `pgtoolbox_watch_namespaces_dropped` and `pgtoolbox_optional_api_refused_namespaces`. The manager and the controller setups run under the 40 s start-up budget.
  With `watchNamespaces`, a namespace whose Role refuses any namespaced permission of the manager role (Deployments, watch on Clusters, ...) is left out at start, logged and counted in `pgtoolbox_watch_namespaces_dropped`, instead of stopping the operator for every namespace. A granted namespace that refuses DatabaseRoles or Poolers says so, and no status message names another tenant's namespace.
  A watched namespace left out at start marks its PgAdmins, consoles and evidence agents Ready=Unknown (`NamespaceNotWatched`) with a Warning Event where it may still write them; new alert `PgToolBoxOperatorNamespacesDropped` (`operator.metrics.prometheusRule`); `pgtoolbox_watch_namespaces_dropped` gains a `reason` label. One namespace's slow or failing permission review no longer fails the start, and `resource/*` is no RBAC wildcard. A Route or Gateway CRD removed at run time no longer fails every reconcile.
  The per-namespace permission review retries lost connections and transient errors; a namespace it cannot review (`review-failed`) or whose review is too large (`review-too-large`) is left out until the next start. The dropped-namespace report runs on the elected leader only, with one Event per transition. The start-up permission reviews are read as JSON and capped at 256 KiB each whatever path prefix the API server URL has, so sixteen hostile reviews in flight stay under a 64 MiB heap budget (18–45 MiB measured), and the `PgToolBoxOperatorNamespacesDropped` alert says what to do for each reason. A Route or HTTPRoute published before an admin narrowed the operator's Role is no longer seen: delete it by hand.
- **Prometheus token audience.** `spec.prometheus.tokenAudience` gives the
  projected token a dedicated audience.
- **Recovery evidence follows the timeline ancestry.** Barman Cloud no longer
  shows a sibling timeline as covered by a default restore: a sibling path is off
  target with "needs targetTLI N", which the recovery panel and restore check
  show. The console caps paths at the agent's own coverage conclusion and requires
  agents with `recovery-timeline-ancestry`; a malformed history no default restore
  reads is a warning naming the file instead of hiding all coverage; an absent
  history of the lowest timeline is no longer a gap; the pgBackRest WAL segment
  size is inferred from segment names before 16 MiB is assumed, and a size only
  inferred or assumed never proves a log-id rollover or timeline switch (at most
  a warning). A Barman path toward an ancestor of `latest` ends where the default
  restore leaves it, and one whose WAL stops before the switch while the child
  already has WAL reads unhealthy, naming the segment missing from the
  repository and saying the former primary may still hold it (CloudNativePG
  archives it before that instance rejoins: do not delete that instance or its
  volume), in both formats; native fuzz targets check that removing a segment or
  a history file never moves a frontier forward. One degraded old backup no
  longer greys out newer covered spans: the console caps paths only for roll-up
  reasons no path explains, and lists the agent's coverage reason on the recovery
  bar. The pgBackRest window `end_lsn` is shown as an exclusive upper bound, not a
  restore target.
  A pgBackRest backup the agent rates not usable is drawn unknown, and "no usable
  backup" caps the window again; after a failover, an end on the parent timeline is
  bounded by the former primary's archive backlog, else by a day; the missing-WAL
  segment says a former primary may still hold the WAL, and shortened reasons keep
  "do not delete that instance or its volume".
  A former primary's readings bound only the end of the timeline it wrote, so
  a double failover or A→B→A no longer pools them, and readings after an end are no
  evidence for it; a pgBackRest backup cut from the 1,000 items read is never drawn
  covered (`backup-not-listed`); the do-not-delete advice names the former primary
  when the console knows it, and a second reason never cuts it.
  Right after a failover, the parent timeline's tail is bounded by the former primary's archiver, and the bar says the repository has no WAL of the live timeline yet. Stale kept paths no longer draw a backup the repository no longer lists as covered, and their purge band is timed from their own scan. The do-not-delete advice no longer names a former primary that has rejoined; `backup-not-listed` says how to act.
  Recovery paths kept stale are capped against the fresh snapshot's timeline and coverage, dropped on a repository change, and dropped after three refresh intervals (at least an hour). Right after a failover the recovery window is a warning (`liveTimelineNotArchived`) that says what to do, instead of healthy with no reason; once the history file is archived the tail says the repository has no WAL segment of the new timeline yet. Stale paths beside a cut backup list are not counted as covered; the purge band uses the earlier of the agent's and the console's clocks. CloudNativePG's `-infinity` last-archived time reads as "nothing archived".
  Kept recovery paths beside a fresh coverage roll-up that differs from theirs are capped at a warning. The window warns (`repositoryAheadOfLive`) when the repository's newest timeline is ahead of the live one and draws restore points past the newest live-line backup as unknown. The purge band covers the span only the oldest backup reaches once the scan is older than one refresh interval. A hibernated Cluster after a failover says it is hibernated, an unread primary gets no `pg_switch_wal()` advice, and dropped kept paths say why (`keptTooOld`, `keptRepositoryChanged`), in English and French.
  Kept healthy paths are capped beside any unhealthy coverage roll-up; the purge band covers every backup a long-stale scan may have lost and no longer flips each refresh cycle. Failing archiving after a failover says so (`archivingFailing`) instead of advising `pg_switch_wal()`; a backup on a sibling timeline no longer moves the repository-ahead span past the fork; the dropped-kept-paths reasons say what to check.
  The edge hint follows one reason map (`edgeAdvice`): no `pg_switch_wal()` while archiving fails, lags or failed recently, and nothing to run when no primary was read. With the primary unread, a False ContinuousArchiving condition is reported as the last attempt, with its age. The purge band follows pgBackRest full-backup chains and every listed Barman backup, and its missed-scan threshold follows the scan's duration, timed from its start.
  The edge hint follows what the console read: nothing to run when the primary was not read or the Cluster is hibernated, and `pg_stat_archiver` only for a designated primary, a primary mid-promotion or a repository ahead of the live timeline. The purge band catches a missed scan on short windows, covers the whole window once retention may have passed the scan, and counts pgBackRest backup-error fulls as anchors. A hibernated Cluster with ContinuousArchiving False says it is hibernated.
  A fenced or restarting primary's `/pg/status` answer (`mightBeUnavailableMaskedError`) no longer reads as archiving OK: archiving is unknown, the backlog sparklines show gaps, no SQL hint is offered and the diagnose rules do not clear. A Cluster hibernated while archiving was failing says its last archive attempt failed, at warning; the edge hint names the archiving instance. Past a missed scan, the purge band covers the whole window when the listed backups may be obsolete, and a pgBackRest time-based retention bounds it from the clock.
  An instance whose manager answered without reaching PostgreSQL (fenced, restarting or rewinding) shows "PostgreSQL not read", with its error ("pg_rewind is running" during a rewind, when its primary role is not read either), on Instances, Replication, the topology, the failover rehearsal and the diagnostics, instead of false, zero or empty fields. The pgBackRest purge band counts the backups ended since the evidence was read, so a burst of fulls under a count retention, or an archive retention keeping fewer backups than the fulls, no longer leaves expired restore points shown as covered.
  With `INSTANCE_STATUS_ENABLED=false`, WAL archiving shows the Cluster's `ContinuousArchiving` condition, attributed to the Cluster status and "not checked on the instance", instead of unknown on every Cluster; a sweep that failed or is stale still leaves it unknown.
  A Backup stop time left unset by a plugin (stamped 1970) is read as unknown, in the purge band and the restore drill. The pgBackRest purge band also covers Backups in progress begun after the read. "Instance self-reports" counts a fenced or restarting instance apart, the failover rehearsal names a masked replica that reports itself primary, and Instances shows "not reported" instead of 0 for an absent ready-WAL count.
  Backup times are read through one plausibility rule: a time before 2000, in the future (beyond five minutes of clock skew) or earlier than the Backup's creation is not a time anywhere (the Overview's last backup, the timeline, the backups screen, the restore drill and the purge band). A Completed Backup counts at the later of its stop and CloudNativePG's completion stamp (`reconciliationTerminatedAt`), which is named as the source when it decides; a queued Backup counts from the operator's start; a failed Backup is timed by the latest of when CloudNativePG marked it failed, the operator's start and its creation. On an instance whose clock runs behind, the Overview times the Backup by its creation and says the instance's and the API server's clocks disagree.
  The pgBackRest purge band follows one rule: a CloudNativePG `Backup` that began or ended since the scan (allowing the refresh slack and five minutes of clock skew), or whose times are not known, may have run an `expire`, as may a backup run outside CloudNativePG when the listing holds more fulls than the retention keeps, WAL across the archive retention's cut, or (time-based retention) a backup ended within one refresh interval before the scan; the band reaches the newest full (the newest backup of the archive retention's type when one is set), or the whole window when retention may drop every listed one. For a scan or two after each backup the band is wider than strictly needed.
- **An archive backlog is not "healthy".** Archiving shows Warning
  `ArchiveBacklog` once segments keep waiting across sweeps (the threshold follows
  CloudNativePG's WAL archiver, `isWALArchiver`, and its ObjectStore's
  `wal.maxParallel`), and recovery screens widen the newest edge from the last
  sweep that saw no WAL waiting and name the count; a failure band is dropped once
  the archiver caught up. The window's end reads "WAL received until", beside a
  separate newest covered target (not restore-tested). The window is never healthy,
  and no target reads covered, while the primary's archiver is unread, the Cluster
  is hibernated, or the agent rates a frontier path below healthy; archiving with an
  unread primary, a hibernated Cluster or too few sweeps after a restart is
  unknown, not ok. A replica cluster's designated primary, which reports no WAL
  waiting, reads unknown (`ArchiveBacklogNotReported`), never ok; a backlog that
  holds at the threshold while nothing is archived is flagged even when the
  archiver's parallelism is unknown; one missed read of the primary does not flicker the bar, the
  end-of-WAL band allows one sweep for archive latency, and a hibernated Cluster's
  window is unknown. The restore check says archiving is failing after the
  agent's last read, keeps archive failures across a failover, reads the archiver
  from `currentPrimary` only, clamps the instance clock, and adds an end-of-WAL
  band advising "restore to end of WAL". Phase and condition caps cover undetected
  or unverified CloudNativePG minors and say why; recovery and timeline reasons
  are translated. The failover rehearsal applies CloudNativePG 1.30.1's election
  rules (on 1.30.0, which ranks a fenced instance differently, it may not match).
  The stall rule compares the instance's clock with itself; `archivingWal` is served
  only for the archiving instance; `cnpg-wal-files-waiting` judges only primary
  readings and says why when there is none; the not-reported message is worded by
  cluster kind; a hibernated Cluster's headline reads inactive.
  The backlog rule reads only the current primary's term, a first archive counts
  as progress, and `archivingWal` is shown only on `status.currentPrimary`.
- **Sign-in under a flood.** Behind a shared proxy address, unauthenticated junk
  (bad OAuth codes, unknown tokens, MCP token and registration requests) is
  bounded per replica, not per shared address, and never spends the budgets
  known MCP clients and token refreshes use; the per-replica caps protect the
  IdP and the API server. With
  `TRUSTED_PROXY_HOPS=0` and a public URL the peer address counts as shared.
  `pgtoolbox_console_throttled_requests_total{bucket}` counts refusals. A replayed,
  spent or expired MCP code or refresh token is checked before it spends any
  shared budget, and each live grant has its own; sign-outs are bounded per person
  so the state ConfigMap stays under 1 MiB
  (`pgtoolbox_console_shared_state_bytes`,
  `pgtoolbox_console_shared_state_signouts_refused_total`). A sign-out counts
  against the person sealed in the session at sign-in (an HMAC tag); the state ConfigMap never drops a
  sign-out it holds and refuses new ones past its bounds (`reason` `subject`,
  `unnamed` or `budget`), and a dead token-only session is not shared. The MCP
  token endpoint and known-bearer reviews each have a per-person share
  (`oauth_subject_tokens`, `known_reviews_subject`); a replayed refresh token is refused before the
  review; store-outage refusals are bounded; each replica's signed-out table is
  bounded.
  A sign-out of a session sealed with its person's tag is shared even when the API
  server refuses the token at sign-out; a person past 16 sign-outs keeps their latest
  ones (each replaces that person's own earliest-ending one, nobody else's entry
  moves); `signouts_refused_total` reasons are `replaced`, `unnamed`, `budget` and
  `merge`; new gauge `pgtoolbox_console_shared_state_signouts{bound}`.
  A full sessions document is shared fairly: a newcomer's sign-out takes the
  place of an entry of the person holding the most (`reason="evicted"`), and
  concurrent replacements a merge drops are counted under `merge`; the shared-state
  ConfigMap stays within 1 MiB, dropping the oldest restore drill results first
  (`pgtoolbox_console_shared_state_dropped_total`).
  A full sessions document gives up a person's oldest sign-out, never their newest, so a sign-out after a cookie theft stays shared. Past 80 % of the MCP grant index or codes table, a person holding at least the mean share is refused. "Since" times keep the room the state ConfigMap leaves instead of all being dropped, and prune and merge hold the state lock about half as long.
  The MCP grant and code fair share no longer depends on arrival order: past 80 %, a person holding four or more is refused, so a hundred identities hold at most 1,360 codes and 1,460 grants (refresh re-records and a first replay placeholder are exempt). Among people holding equal counts, a full sessions document keeps the most recently recorded sign-outs. The size check counts `binaryData`, and a re-probe aborted by an error no longer changes source states.
  The MCP endpoint advertises no list-change notifications, so assistants hold no request open between calls; a `subscriptions/listen` request a client opens anyway counts against a cap of sixteen per person and replica, not against the four requests in flight. An MCP write confirmation is one entry of the shared codes table whatever steps it records, so past 80 % a person may still have four confirmations in flight. Shared state format 2: a sign-out read back with a recording time far in the future is kept but ordered last.
  Replicas whose clocks disagree by more than five minutes no longer rewrite the shared-state ConfigMap back and forth after a sign-out. A shared-state document of an older format version is read and taken over; a newer one is left alone, logged once and counted in `pgtoolbox_console_shared_state_foreign_documents`. An MCP confirmation whose write-through failed no longer erases another replica's spend or mark, which could let a confirmed write run twice.
  A failed MCP confirmation write over an expired copy of its code no longer leaves the code refused as spent. After a rollback, shared-state documents a newer console wrote are taken over once no newer console has written for 30 minutes (per-version annotation; `grants.json` is reset); deleting the key recovers at once. An unreadable `grants.json` is logged once per episode.
  A console replica cut off from the API server for more than 10 minutes, or one that missed a take-over, no longer brings back a revoked MCP grant, and a revocation made while cut off is kept until it reaches the state ConfigMap. A replica no longer forgets a grant it had learned when a delayed watch event arrives after a newer read (a Disconnect could fail with "no such grant"). A single-use code can no longer be spent twice during a take-over. Shared-state documents of format version 100 or more are never taken over, documents with no version are rewritten, and annotations of console versions gone for 30 minutes are removed.
  A single-use MCP code or confirmation can no longer be spent on two replicas when the watch overtakes a conflict re-read. The shared state recovers from an API server revision that went back, and exhausted writes count as failing (`pgtoolbox_console_shared_state_write_exhausted_total`). Disconnecting an assistant answers 503 "retry" until the revocation is written; unwritten and code-replay revocations are never pruned before they are written, and survive a recreated ConfigMap. A replica's batch write no longer races its own write-through, which could make a confirmation answer fail as "could not be recorded".
  A write-through its caller abandoned, or that conflicted or was refused once, no longer leaves a replica failing: a failing replica retries a write until one lands, and a caller that gives up while waiting starts none. Disconnecting an assistant while the ConfigMap does not exist is answered done (logged, written when it returns). New gauge `pgtoolbox_console_shared_state_mode_since_timestamp_seconds`. On the Assistants page, a 503 on Disconnect no longer says "Not started": the grant stays listed as being written to the other replicas, with Retry, and Disconnect all is offered even with one assistant.
  A replica whose watch of the shared state is refused or broken no longer counts as live because a write landed: it reopens the watch at once, then with jittered backoff, and the read that reopens it is bounded at 10 seconds. With MCP OAuth on, `/readyz` waits for the first read of the shared state, and no longer drops every replica on a transient API server error after the ConfigMap was found missing or forbidden; a missing ConfigMap is polled fast only while a disconnection is held or for two minutes, then about every ten seconds. On the Assistants page, focus moves to the status note after a disconnection, Retry does not ask for the name again, and the 503 note no longer promises "a few seconds". The revocation list read and its watch opening time out after 10 seconds and are retried.
  A grant is written to the shared state before its first token is issued (503 `temporarily_unavailable` if that write fails), and a code from a signed-out session buys nothing. A malformed grant id is refused without a read. The signed-out page says when assistants may still be connected.
- **Exposure NetworkPolicy.** `networkPolicy.from` selectors are validated by the
  CRD; broad peers are detected (selectors pinning no value or only shared
  namespace labels, wide, private-range or unique-local ipBlocks wider than /64);
  a NetworkPolicy the API server refuses, by its schema or an admission policy or
  webhook, stalls with `ExposurePolicyInvalid` (on `ExposureConfined` too) before
  anything is exposed (it is applied first).
  A console whose hostname and image are both outside the allow-lists withdraws
  its Ingress, Route or HTTPRoute (the hostname is checked first) and names both.
  PgAdmin, like the console, checks its hostname first and withdraws a published Ingress or Route under a disallowed name; both kinds report `ExposureReady=False` (`HostnameNotAllowed`) with an empty `status.url`. Operator start-up steps have a 20 s deadline, below the liveness kill, and a 401 from an optional-API probe fails the start.
  A paused PgAdmin or PgToolBoxConsole withdraws a refused hostname; `ExposureReady` no longer keeps `HostnameNotAllowed` once the hostname is fixed while another stall holds; the refusal names the chart value `operator.exposure.allowedHostSuffixes`. Start-up steps fail at their deadline, naming the step, against an API server that never answers, and watched namespaces are probed sixteen at a time.
- **Admission.** A PgAdmin's `configDatabase` must start with `pgadmin_`
  (CloudNativePG adopts and resets an existing role). The restore-drill delete
  guard is one parameterless policy (sealed drills only); the console checks a
  drill's prefix itself. The guard also holds ServiceAccounts of other namespaces,
  the operator's included, unless they hold `*` on restore drills cluster-wide.
- **Release pipeline hardening.** `wait-ci` names the exact dispatch
  commands and the checklist says to run `make release-preflight` before pushing a
  tag; npm installs of the docs site and the Headlamp plugin run with
  `ignore-scripts` and a minimum release age; the actions allow-list for the
  repository is documented. The daily Actions cache prune keeps the newest member
  of every logical cache (module, toolchain, node, CodeQL, each job's build cache),
  deletes superseded copies and closed pull requests' caches, evicts rebuildable
  build caches first only if the newest members still exceed the budget, and
  survives a 404 on one delete.
- **Release gates.** `wait-ci` and `release-preflight` accept only a
  `workflow_dispatch` or `schedule` run of `ci.yml` and `security.yml` on the tagged
  commit, because a docs-only push to main skips the image, e2e and OLM jobs; each
  image carries its own OCI title and description (the repository's had replaced
  them); the verify docs name cosign v3 as the minimum; the docs say a pushed tag
  cannot be deleted; the CI image cache has one scope per architecture; the
  anonymous-pull check polls for 20 minutes so package visibility can be flipped
  during the run and, while it waits, names the settings page of every private
  package in a `::notice`, and a registry outage (5xx, timeout) is reported as
  such rather than as a private package. `release-preflight` refuses a commit
  that is not an ancestor of `origin/main` before any check-run call, and its
  Unreleased message names the core `## [X.Y.Z]` heading for a candidate. A release candidate and its final tag are cut on the
  same commit with the CHANGELOG already dated (`release-preflight` and the
  workflow refuse `Unreleased` for a candidate too); the release's `prepare` job
  holds `actions: read`, which the full-tier check needs; Pages after a release
  builds the tag; a daily `cache-prune.yml` keeps the Actions cache under its
  limit; `verify-pins-cnpgstatus` runs every pin test; the repository-settings page
  matches the live rulesets; the e2e clients drop idle connections before the
  console closes them.
  `check` requires a real `YYYY-MM-DD` date, `wait-ci` names a failing API call,
  the draft release is no longer created with `--latest`, `make doctor` reads
  govulncheck's own version, the repository settings enforce SHA pinning and the allowed-actions list, the
  watchNamespaces e2e also runs on chart changes, and cache pruning retires mise
  caches of an old `mise.toml`.
  Built with Go 1.27.4 (GO-2026-6859, an HTTP/1 server crash in `net/http`).
  `check-toolchain.sh` ties the Dockerfiles' `golang` and `node` images to `mise.toml`, and Dependabot leaves them to the toolchain bump; `release-preflight` checks that the tag points at the SHA. The restore-drill guard is on by default and rendered by plain `helm template`; the kustomize install passes the default images by digest.
  CI path filters run the e2e and gate jobs for `internal/backupresolve`, `hack/lib` and the gate scripts, and turn every job on for a path they do not map. `check-toolchain.sh` requires equal `golang`/`node` digests across Dockerfiles; `release-preflight` accepts any revision; `make doctor` checks promtool and helm-unittest. Chart NOTES warn when the restore-drill guard is not enforced.
  The allowed-actions list names each action `owner/repo@*`: an exact-SHA list would refuse every Dependabot bump once `allowed_actions` is `selected`, and the SHA pins are enforced by the full-length-SHA setting.
  `make test-hack` and the file checks of `check-repo` (toolchain pins) run in `lint-files`, so workflow, settings-doc and `hack/` changes are checked; the cache prune removes `buildkit-blob-*` caches unused for 3 days and keeps the cache under 6 GiB; `release.sh check` and `preflight` read the CHANGELOG and charts from the tagged commit, and a dispatched release must run from the tag it publishes.
  The Actions cache is pruned after every CI and Security run on main (this repository's only), with a 4 GiB budget, and buildkit layers are exported by the nightly run only; `make verify-manifests` stops when the local helm major differs from `mise.toml`; a `Chart.yaml` change runs the file and hack-script checks; the restore-drill guard NOTES name Kubernetes 1.34.
  Release candidates (`v0.1.0-rc.1`) no longer carry a `v` in the image, chart and notes version: one resolver, `release.sh resolve`, feeds the workflow and every script, and the dry run rehearses it.
  The console embeds its documentation as one deterministic gzip archive (`data/bundle.gz`), budgeted at 1 MiB compressed and 4 MiB decompressed; the generator names the limit a site build breaks.

[Unreleased]: https://github.com/fyannk/pgToolBox/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/fyannk/pgToolBox/releases/tag/v0.2.0
[0.1.0]: https://github.com/fyannk/pgToolBox/releases/tag/v0.1.0
