---
sidebar_position: 7
title: Operator metrics
---

# Operator metrics

The operator serves `/metrics` over **HTTPS** on `--metrics-bind-address`
(`:8080`), HTTP/2 off, TLS 1.2 or newer. **Every scrape needs a token**: the
endpoint authenticates it with a TokenReview and authorizes it with a
SubjectAccessReview for `get` on the non-resource URL `/metrics`. The scraper's
ServiceAccount therefore needs the metrics-reader ClusterRole.

| Chart value | Effect |
|---|---|
| `operator.metrics.readerClusterRole`, `readerSubjects` | Renders `<release>-metrics-reader` (`get /metrics`), bound to the listed subjects only. |
| `operator.metrics.tls.certSecret` | A `kubernetes.io/tls` Secret (cert-manager, or on OpenShift the service CA through the metrics Service's `service.beta.openshift.io/serving-cert-secret-name`), mounted and passed as `--metrics-cert-dir`. |
| `operator.metrics.tls.caSecret`, `serverName` | The CA the monitors verify with. Empty: the monitors skip verification (`insecureSkipVerify`); the token still decides who may read. |
| `operator.metrics.serviceMonitor` | A metrics Service and a ServiceMonitor that sends the Prometheus pod's ServiceAccount token. |
| `operator.metrics.podMonitor` | A PodMonitor; it cannot send a token itself, so it needs `bearerTokenSecret`. |

Without `certSecret` the operator generates a self-signed certificate at start.

Both monitors set `honorLabels: true`. The per-object gauges below carry the
object's own `namespace` label, kube-state-metrics style; without it Prometheus
would rename that label `exported_namespace` and put the operator's namespace
in its place. The operator exports no other label a target label could clash
with, so series without a `namespace` label of their own keep the operator's.

## What it exports

Besides controller-runtime's standard `controller_runtime_*`, `workqueue_*` and Go
runtime metrics:

| Metric | Labels | Meaning |
|---|---|---|
| `pgtoolbox_config_info` | `name`, `value`, `source` | The effective [configuration](index.md#configuration) and where each value came from; Secret-sourced values are redacted. |
| `pgtoolbox_cached_objects` | `kind`, `managed` | Objects held in the operator's cache per kind, split on whether pgToolBox manages them. |
| `pgtoolbox_build_info` | | The operator's build. |
| `pgtoolbox_pgadmin_info` | `namespace`, `name`, `clusters`, `image` | One series per `PgAdmin`; `clusters` is the number of Clusters it registers, not their names. |
| `pgtoolbox_pgadmin_condition` | `namespace`, `name`, `type`, `status` | 1 for the current status of each condition. |
| `pgtoolbox_evidenceagent_info` | `namespace`, `name`, `cluster`, `issuer`, `image` | One series per `EvidenceAgent`. |
| `pgtoolbox_evidenceagent_condition` | `namespace`, `name`, `type`, `status` | 1 for the current status of each condition. |
| `pgtoolbox_evidenceagent_producer_epoch` | `namespace`, `name` | `status.producerEpoch`. |
| `pgtoolbox_pgaccessrequest_info` | `namespace`, `name`, `capability`, `phase`, `subject_kind` | One series per `PgAccessRequest`; never the subject's name nor the justification. |
| `pgtoolbox_pgaccessrequest_condition` | `namespace`, `name`, `type`, `status` | 1 for the current status of each condition. |
| `pgtoolbox_pgaccessrequest_expires_timestamp_seconds` | `namespace`, `name` | `spec.expiresAt` of an Approved request that has one; gone once the request leaves Approved. |
| `pgtoolbox_pgaccessrequest_rolebindings` | `namespace`, `name` | RoleBindings the request controls (its label and its controller reference), whatever its phase. Above 0 on an Expired, Revoked or Denied request is access that outlived it. Absent when the RoleBindings could not be listed. |
| `pgtoolbox_watch_namespaces_dropped` | `reason` | Namespaces of `WATCH_NAMESPACES` left out of the watch at start, per cause (a fixed set, every series exported, 0 when none): `clusters-unlistable`, the operator may not list CloudNativePG Clusters there (deleted since the install, or not bound); `permissions`, it lacks another namespaced permission of its manager role there (a narrower Role bound in place of the chart's; the log names the permission); `review-failed`, its permissions there could not be reviewed (an API server error, a reset or refused connection, or no answer in time, after the retries); `review-too-large`, its permission review answered more than 256 KiB (its RoleBindings grant the operator far more rules than its manager role). None is reviewed again before the next start. An optional API refused never counts here. Their objects are not reconciled until the namespace is back and the operator restarts ([dropped namespaces](index.md#namespaces-dropped-from-the-watch)). |
| `pgtoolbox_optional_api_refused_namespaces` | `group`, `kind` | Per optional API, the watched namespaces whose Role refuses it while others allow it: the feature is off in those namespaces only (no namespace is left out for it). 0 when none does, or when the API is off everywhere. |

These are computed from the cache at scrape time, kube-state-metrics style. A
failed list yields no series: *absent*, not zero. The two start-up gauges
(`pgtoolbox_watch_namespaces_dropped`, `pgtoolbox_optional_api_refused_namespaces`)
are set once at start and change only with a restart; every replica exports
its own.

`PgToolBoxConsole` has no per-object gauges: its conditions are visible on the
object only.

## Alerts

`operator.metrics.prometheusRule.enabled` renders `<release>-operator`, a
PrometheusRule with the operator's alerts (`files/alerts/operator.rules.yaml`
in the chart, unit-tested with promtool by `make rules-test`); `labels` adds
the labels your Prometheus `ruleSelector` needs.

| Alert | Fires when | Severity |
|---|---|---|
| `PgToolBoxOperatorNamespacesDropped` | `max by (namespace, reason) (pgtoolbox_watch_namespaces_dropped) > 0` for 5 minutes: some tenant's objects are not reconciled. The `reason` label tells the causes apart, and the description says what to do for each (each needs a fix, then a restart); the operator log names each namespace. Runbook: [namespaces dropped from the watch](index.md#namespaces-dropped-from-the-watch). | warning |
| `PgToolBoxObjectStalled` | A `PgAdmin`, `EvidenceAgent` or `PgAccessRequest` has `Stalled=True` for 15 minutes. The `kind` label is `pgadmin`, `evidenceagent` or `pgaccessrequest`. | warning |
| `PgToolBoxAccessGrantOutlivesRequest` | An Expired, Revoked or Denied `PgAccessRequest` still controls a RoleBinding for 5 minutes: its subject keeps the access. | critical |
| `PgToolBoxAccessRequestPastExpiry` | A `PgAccessRequest` is still Approved more than 5 minutes after its `expiresAt`, for 5 minutes. | critical |

### PgToolBoxObjectStalled

`Stalled=True` means the reconciliation hit an error that retrying cannot fix,
such as a cross-object check that failed. The operator waits for a change to
the object or to what it references. Read the condition's message:

```sh
kubectl -n <namespace> get <kind> <name> -o jsonpath='{.status.conditions[?(@.type=="Stalled")].message}'
```

Fix the spec or the referenced object; the next reconcile clears the condition.
An error that keeps failing without being terminal shows as `Ready=False`
instead, and this alert does not cover it.

### PgToolBoxAccessGrantOutlivesRequest

The request is over, but a RoleBinding it controls still exists, so its subject
keeps the capability. The usual cause is a failed delete: the operator records
the new phase even when the RoleBinding delete fails. The operator log and the
request's events name the error. Delete the RoleBinding by hand:

```sh
kubectl -n <namespace> delete rolebinding -l pgtoolbox.fyannk.dev/access-request=<name>
```

Then fix what refused the delete, often the operator's permissions in that
namespace.

### PgToolBoxAccessRequestPastExpiry

The request's `expiresAt` passed more than 5 minutes ago and it is still
Approved: the operator has not expired it, so its RoleBinding still grants the
capability. Check that the operator runs, holds its leader lease, and watches
the namespace ([dropped namespaces](index.md#namespaces-dropped-from-the-watch)).
