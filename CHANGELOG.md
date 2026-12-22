# Changelog

English | [한국어](CHANGELOG.ko.md)

All notable changes are documented here. Format: [Keep a Changelog](https://keepachangelog.com), versioning: [SemVer](https://semver.org).

## [Unreleased]

## [0.7.2] - 2026-12-22 (not released, no tag; ships with the next minor release, 0.8.0)

Impact: required. Secrets that were shown before are now masked.

### Security
- Masking now also covers `DB_PASS=...`, `--password VALUE` and `--token VALUE`, quoted values with spaces, URLs with an empty user or an `@` in the password, `Authorization: Token ...`, and OpenShift (`sha256~`), GitHub fine-grained, Slack and `sk-` tokens.
- Masking now applies to the messages of events and status conditions in `events`, `why`, `status` and `changes` (text and JSON), not only to log lines. `events`, `status` and `changes` gained `--no-redact`.
- It is pattern matching and cannot recognise every secret.

## [0.7.1] - 2026-12-15 (not released, no tag; ships with the next minor release, 0.8.0)

Impact: required. A cluster that could not be read is no longer reported as healthy.

### Fixed
- `status` printed "Everything looks healthy" and exited 0 when nothing could be read, for example with an expired login. It now exits 1 and says to log in again. `why ns/x` did the same, and `changes` said "No changes found"; both now fail too. A script that treated exit 0 as healthy will now see exit 1 in these cases.
- When only some kinds are forbidden and nothing is wrong in the rest, `status` and `why ns` say "No problems found in what could be read" instead of claiming everything is healthy (exit code still 0). `why ns -o json` lists them under `skipped`.
- `why`: every `CreateContainerConfigError` was blamed on a missing ConfigMap/Secret. A refused `runAsNonRoot` setting (image runs as root, or its user is a name) is now named with its fix, and other messages are no longer attributed to ConfigMaps.

## [0.7.0] - 2026-12-14

Headline: `why` now says why a workload's pods are never created, the context picker shows server addresses, and values are accepted in any letter case. Includes everything from the unreleased 0.6.1 to 0.6.3.

### Security
- Updated `golang.org/x/net` to v0.64.0, which fixes GO-2026-7051 (reachable through the HTTP client of `kubekaze update`).

### Changed
- `ctx`: the picker shows the API server address next to each context (`api.ocp.beom.zh:6443`), so contexts named only `default` or `admin` can be told apart. The scheme, path and any credentials in the URL are left out; typing part of the address filters the list too.

### Fixed
- `why deploy/x` (also `sts`, `ds`, `rs`, `job`) answered "All 0 pod(s) look healthy" with exit 0 when the pods were never created. It now says why: ResourceQuota, missing ServiceAccount, admission webhook, security policy or LimitRange, from the `FailedCreate` events and the `ReplicaFailure` condition, and exits 3. A workload scaled to 0 is said to be so. In `-o json` such an entry has `workload` instead of `pod`.
- Evicted pods whose status column reads `ContainerStatusUnknown` or `Error`: `rm pods --status Evicted` now selects them, `why` still names the eviction after the event has expired, and a container without a recorded end time no longer shows as ended `106751d ago`.
- Wording: `No node has enough cpu.` lost the stray period; the exit 137 hint points to the events above, not below.
- Documentation: repaired the broken `why` / `logs` sentences in the README, and SECURITY no longer says "pre-release" or claims a per-command RBAC list that does not exist yet.
- Letter case no longer matters when typing values. Tab completion offered nothing for `--type warn`, `--status crash` or `--reason back` (the shell compares case-sensitively); it now completes them, also after a comma (`--reason BackOff,fail`). `--reason` gained completion for common reasons. `--sort`, `-o`, and the words `pods` / `rm PODS` accept any case. Filtering by `--type`, `--reason` and `--status` already ignored case.

## [0.6.0] - 2026-12-03

Headline: pick pods from a list with `sh`, `logs pods` and `why pods`; copy-paste alias setup; and the fix that makes `sh` work again where the WebSocket connection is refused. Includes everything from the unreleased 0.5.1 to 0.5.5.

### Added
- `kubekaze logs pods` and `kubekaze why pods` (also `logs` / `why` with no target) open a list of the namespace's pods in a terminal, like `rm pods`: Tab marks pods, Enter confirms. `why` lists unhealthy pods first, then pods that restarted; `logs` tails all marked pods together. Without a terminal they still ask for a target. `pods` is offered by tab completion.
- `kubekaze sh` with no target, in a terminal, lists the running pods of the namespace (name, status, age) and lets you pick one with the arrow keys and Enter, like the list of `rm`. Pods that are not running or are being deleted are not offered. Without a terminal it still asks for a target.
- `why` and `logs` accept the kind and the name as two words, like kubectl: `kubekaze why pod api-7d9f` is the same as `pod/api-7d9f` (`deploy api`, `ns shop` work too), and tab completion offers the names after the kind word. Anything else with two arguments is refused with a message that shows the forms that work.

### Changed
- `ns`: the pod and warning counts are read at the same time and given 8 seconds. On a slow cluster the picker used to wait up to a minute; now it appears after at most 8 seconds, showing what was read in time (warning counts only for the namespaces read completely) and saying so (`--no-summary` skips the lists).
- `completion install --alias kk` now prints the commands to paste for your shell (`echo 'alias kk=kubekaze' >> ~/.bashrc` and `source ~/.bashrc`; zsh, fish and PowerShell equivalents) instead of only saying the alias must be defined. `completion --help`, `completion install --help` and the README show the same copy-paste lines.

### Fixed
- `sh <pod> -- <command>` (and the shell itself) failed with "unable to upgrade streaming request: websocket: bad handshake (403 Forbidden)" wherever the WebSocket connection is refused (a proxy or load balancer in front of the API server, or RBAC that allows `create` but not `get` on `pods/exec`). The fallback to SPDY, which `kubectl exec` uses, was checked with the wrong package since client-go 0.37 moved the error type, so it never happened (a regression of 0.4.2). It works again, and a refused connection never runs the command, so it still runs once.
- Tab completion did nothing after `pod/` (and `ns/` offered no names). `pod/` is now offered and completes pod names; `why ns/<TAB>` completes namespaces.

### Tests
- `rm --status` has matched case-insensitively since 0.1.0 (`crashloopbackoff`, `CRASHLOOPBACKOFF` and `CrashLoopBackOff` select the same pods); a test now keeps it that way.

## [0.5.0] - 2026-12-03

Headline: `why ns` for namespaces stuck Terminating, Helm release status, and a fix for `sh` running failing commands twice. Includes everything from the unreleased 0.4.1 to 0.4.3.

### Added
- `why ns/<name>` (also `namespace/`, `project/`) explains why a namespace stays Terminating: API groups that do not answer (a broken APIService), objects waiting for a finalizer that nothing removes, a failing delete, pods stuck on a dead node, or an empty namespace held by its own finalizer. `why ns` does this for every terminating namespace; for an active namespace it lists what is unhealthy in it. `status` lists namespaces that have been terminating for over 2 minutes.
- `status`: Helm releases whose newest revision failed (critical when nothing ever succeeded, otherwise a warning that names the last good revision) or has been pending for over 15 minutes are reported. Releases are read from the labels and timestamps of their Secrets only, never the release body that holds the chart values.
- `why <pod>`: shows the Helm release that manages the workload (revision, status, age) and, when that release failed or is stuck, adds it as a supporting cause.

### Fixed
- `changes`: a ConfigMap, Secret, Service or Ingress that was created and then edited within the window was reported only as created. The later edit is now listed too.
- A pod whose program ends with exit code 0 and is started again (a Deployment pod with a command that returns) showed `Completed` between two starts, was left out of `status`, and `why` found "no problem". It is now reported as a pod that finishes by itself and is restarted. Pods of Jobs are not affected.
- `sh <pod> -- <command>`: a command that ended with a non-zero exit code was run a second time (the WebSocket attempt's failure status was taken for a failed connection and retried over SPDY), so its output and side effects happened twice. It now runs once; only a failed connection falls back. This also applied to the shell probe and `logs`/attach streams that use the same executor.

## [0.4.0] - 2026-12-01

Headline: more accurate diagnosis of dead pods and struggling clusters, found on a real OpenShift cluster. Includes everything from the unreleased 0.3.1 to 0.3.5.

### Added
- `why node` / `why nodes`: kubelet serving certificate requests waiting for approval for more than 10 minutes are reported as the cause of failing logs, exec and metrics for that node.

### Changed
- `why <pod>`: the log lines quoted as evidence are now the ones that report a problem (error, fatal, panic, denied, ...) found in the last 200 lines, not simply the last three; long lines are cut. "Last log lines" still shows `--log-lines` lines.
- `why <pod>`: exit codes 126, 127, 128, 134, 139, 143 and 255/Unknown say what they usually mean and what to check, instead of "the application fails on its own". A container restarting after exit code 0 is reported as a program that ends by itself. The runtime's termination message is quoted when there is one.
- Events are read 500 at a time instead of in one response, which matters on clusters holding very many of them. The `ns` summary asks only for warnings and stops after 50000; if it stops, warning counts are shown only for namespaces read completely, with a note.
- `events --type Warning` (or `Normal`) is filtered by the API server.
- When the server expires a paged list on a slow cluster, what was read is shown with a note instead of failing.

### Fixed
- `why <pod>`: an init container that ended with an error (`Init:Error`) got no suspected cause at all, and one in a crash loop did not show its exit code. Both are now explained, with the init container's log.
- `why <pod>`: a container that exited because it lost its leader lease was called an application error. It is now reported as such, with the API server and etcd to check, using the container's log.
- `why <pod>`: in a pod with several containers, the log was read from the first container that had ever restarted. It is now read from the one that is failing (not ready, then most recently ended).
- `why node`: a burst of restarting operators and controllers (as on OpenShift) now gets the API server / etcd hint instead of "pods that have nothing to do with each other".
- `top`: a node the metrics API returns nothing for was silently left out of the table. It is now listed first as `<unknown>`, with what to check next (`"noMetrics": true` in `-o json`).

## [0.3.0] - 2026-11-27

Headline: `kubekaze changes`, what changed just before it broke. Includes everything from the unreleased 0.2.1 to 0.2.5.

### Added
- `kubekaze changes [--since 1h] [-n|-A]`: what changed just before it broke, oldest first: Deployment, StatefulSet and DaemonSet rollouts (image and env/resource/command/probe differences for Deployments, never environment values), created objects, edits of ConfigMaps, Secrets, Services, Ingresses and workload specs with the field manager that made them, Helm release revisions, autoscaling, and node reboot / NotReady / cordon events. `-o json` and `--since` completion. Deleted objects and previous values cannot be shown.
- `why node` / `why nodes`: a failing container storage on the node (I/O error or failed overlay mount in a pod's status) is reported as a node problem.
- Simplified Chinese and Japanese versions of the README, security policy and concept document, linked from every language and included (README) in release archives. The CHANGELOG and release guide stay in English and Korean; command output and `--help` stay in English.

### Changed
- `events` / `why`: events that differ only in throwaway IDs (container and layer IDs, restart attempt number) are collapsed into one row that shows the latest message. Different containers and image digests stay separate.
- `why node`: the restart burst says how many more *containers* are not listed.
- `why node`: a restart burst now shows when the last of it ended (date, time and zone) and each container's exit code, reason and time, so the matching node logs can be found without extra `kubectl` calls.
- `why node`: a restart burst or reboot with nothing newer for more than 24 hours is shown under "Past events" and no longer counts as a current problem (the node stays healthy and the exit code is not 3). `why nodes` mentions past events of healthy nodes in one line each; `-o json` marks them with `"past": true`.
- `why node`: when control plane components restart together, the hint points at the API server and etcd instead of saying the pods have nothing to do with each other.
- `completion install --alias kk` and the help texts now say that `--alias` only wires up tab completion for a name you already have and does not create the command `kk`, and show how to define it (`alias kk=kubekaze` or a symlink). The root help line "also for an alias" read as if the alias were created.

## [0.2.0] - 2026-11-20

Includes everything from the unreleased 0.1.3 to 0.1.8: new `ns` summary, `ls`, `top`, node restart signals, and fixes found while testing on a real OpenShift cluster.

### Added
- `why node`: container restart history is now part of the diagnosis. Several unrelated pods whose containers restarted within 10 minutes of each other (last 7 days) are reported as a node-level event, with what to check inside the node (`last -x reboot`, `journalctl --list-boots`, `coredumpctl list`, `dmesg -T`), because Kubernetes cannot see kernel or runtime crashes and core dumps. When the node already has a problem, containers with 10 or more restarts in the last 7 days are listed worst first; they never make a healthy node look unhealthy.
- `kubekaze top`: read-only usage snapshot from the metrics API (metrics-server). Nodes with CPU and memory vs allocatable (highest first, above 80% in red) and the top pods (`--limit`, default 10) by `--sort cpu|memory` in the current namespace or with `-A`, shown with the percent of their limit so throttling or near-OOM pods stand out. `top ns` (or `--by-namespace`) sums usage per namespace. `-w/--watch [--interval 5s]` redraws in place on a terminal and prints plain repeated snapshots otherwise; Ctrl-C exits with 130. `-o json` and tab completion for `--sort`, `--limit`, `--interval`.
- When metrics-server is missing or the metrics API is forbidden, `top` prints one line saying what to install or which RBAC is needed and exits 1.
- `kubekaze ls`: one-screen overview of the current namespace (`-n`, `-A`): Deployments, StatefulSets and DaemonSets (ready/desired), Jobs, CronJobs, Services, Ingresses, OpenShift Routes (only when the cluster has them), PVC phases, and the names of ConfigMaps and Secrets. Unhealthy objects come first, large healthy sections are summarised with a count, and kinds you may not read are reported as skipped.
- `kubekaze ls <kind> [name...]` lists one kind in detail (`deploy`, `sts`, `ds`, `job`, `cronjob`, `svc`, `ingress`, `route`, `pvc`, `cm`, `secret`); tab completion offers kinds and object names. `-o json` is supported.
- Secrets are shown by name, type and key count only; their data is never printed.
- `ns`: the interactive picker shows, next to each namespace (or OpenShift project), the pod count, the number of unhealthy pods (same rules as `status`) and the number of Warning events from the last hour. Pods and events are listed once cluster-wide, not per namespace; filtering still matches the name. If you may not list them cluster-wide, a note says so and the plain name list is shown (`--no-summary` skips the calls).
- `ns --list` (`-l`) and `ns -o json`: the same summary non-interactively, for pipes and scripts. Plain `ns` piped still prints just the names.
- `why node`: a failing node-level network agent (ovnkube-node, calico-node, cilium, aws-node, flannel, multus, ...) is reported as the cause of pods stuck in `ContainerCreating`, with the failing pod to explain next; several pods stuck for over 5 minutes are reported as a node-level problem.

### Changed
- `why node` on a healthy node says that only the Kubernetes API was checked and where to look inside the node (`coredumpctl list`, `dmesg -T`).
- `why node`: a `Rebooted` event is shown for 7 days instead of 2 hours (ranked lower after the first 2 hours), because a reboot is a fact about the node's past and does not clear itself.
- `status` without `-A` says that only the current namespace and the nodes were checked, because "healthy" there says nothing about the rest of the cluster.

### Fixed
- `sh --debug -- <command>`: `--debug` was silently ignored and the command ran in the application's own container. It is now refused with a message, because a debug container is interactive.
- `why <pod>`: a `CreateContainerError` caused by the node's container storage (for example `creating overlay mount ... input/output error`) was reported as "missing ConfigMap/Secret". It is now reported as a failing node filesystem, with what to check on the node. A real missing ConfigMap/Secret is still reported as before.
- `why` / `events`: very long event and evidence messages (runtime errors can exceed 1000 characters) are cut at 240 characters in tables. `-o json` keeps the full text.
- `why <pod>`: log lines are quoted only as evidence for the container they were read from, not for another container of the same pod.
- `completion --alias` (bash): tab completion did nothing for `kk` unless `kk` was also a defined shell alias, because the script ran `kk __complete` and bash then fell back to file names. It now asks `kubekaze` itself.
- `why node` / `status`: a Ready node was reported as silent when its heartbeat was a few minutes old. The kubelet only rewrites the node status about every 5 minutes (liveness is a Lease), so the limit is now 10 minutes.
- `why node`: warnings older than 2 hours (OpenShift keeps events for days) are no longer treated as causes, and an `ImageGCFailed` "container not found" message is recognised as harmless noise instead of a disk problem.

## [0.1.2] - 2026-11-19

### Added
- `why node` (or `nodes`) checks every node and prints only the ones with problems, plus a summary of the healthy ones. It used to be read as a pod named "node".
- Tab completion for `why` offers `node/`, `nodes` and node names; `job/` and job names are offered for `why`, `sh` and `logs`.

### Fixed
- `completion install --alias kk` did not work in a new bash or fish shell, because both load completion files by the name you type. It now also writes a file named after the alias (bash: `.../completions/kk`, fish: `kk.fish`).
- `completion install --help` and the README list which file is written for each shell.

## [0.1.1] - 2026-11-19

### Added
- `kubekaze update`: update the binary online (`--check`, `--version`), from an internal mirror (`--url`, `KUBEKAZE_UPDATE_URL`) or from a downloaded archive without any network (`--from`). Checksum-verified, sanity-run before replacing, atomic replacement, refuses Homebrew/krew installs and plain http. No automatic update checks.
- `why node/<name>`: node conditions, heartbeat, taints, events and unhealthy pods on the node, with ranked causes (kubelet down, disk/memory/PID pressure, CNI or runtime problems, cordon).
- `completion --alias <name>` and `completion install --alias <name>`: tab completion for a shell alias such as `kk`.
- `ctx` checks the API server and the login right after switching and warns about an expired login or an unreachable cluster (`--no-check` skips it).
- `ctx` picker groups contexts that share a cluster and user (what `oc project` creates per namespace); `--all` lists every context.
- Detailed `--help` for every command: what is checked, how targets work, safety rules, many examples, exit codes and environment variables.

### Changed
- `status` always checks nodes (not only with `-A`), reports a missing heartbeat as `Unknown`, and shows the kubelet's reason for NotReady.

## [0.1.0] - 2026-11-19

First release.

### Added
- CLI with `status`, `why`, `events`, `sh`, `logs`, `rm`, `ctx` and `ns` commands, built on client-go and the user's kubeconfig.
- `status`: unhealthy-only view with exit code 3 when problems exist.
- `why`: timeline, owner chain, recent rollout and rule-based ranked suspected causes (OOMKilled, image pull, scheduling, probes, volumes, ...).
- `events`: cross-namespace events sorted by time, collapsed repeats, filters and per-namespace summary.
- `sh`: shell probing (bash/sh/ash/busybox), workload targets, one-off commands, unprivileged ephemeral debug container pinned by digest.
- `logs`: multi-pod tail with automatic previous-run logs, error highlighting and secret masking.
- `rm`: bulk pod deletion with preview, UID preconditions, confirmation, production guard and `--max` cap.
- `ctx` / `ns`: context and namespace switching with previous (`-`); OpenShift projects.
- Shell completion for bash, zsh, fish and PowerShell (`kubekaze completion`, `kubekaze completion install`) with live completion of contexts, namespaces, pods, workloads and flag values.
- Grouped `--help` with examples for every command; "Did you mean" hints for mistyped commands and flags; exit code 2 and a usage line for wrong command lines.
- `kubekaze version` command.
- Terminal escape-sequence sanitising of cluster-provided text.
- Build and release setup: GoReleaser (linux/macOS/windows x amd64/arm64), CI matrix, govulncheck, Dependabot; GitHub Actions pinned by commit SHA.
- Project concept and design docs, English and Korean README, security policy, Apache-2.0 license and NOTICE.
