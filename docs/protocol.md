# Go core protocol

The desktop and terminal apps call `internal/core` in-process. The desktop uses the generated mygo `Desktop.request` binding, which passes JSON strings through `Desktop.Request`. `cmd/siu-tui` calls `Service.Request` directly with the same envelopes. `cmd/testhost` exposes a loopback adapter for browser tests. [Core service](../internal/core/service.go) · [Desktop binding](../desktop.go) · [Test adapter](../cmd/testhost/main.go)

## Request and response

Send a JSON object containing a `method`, an optional `params` object, and an optional `id`. Missing `params` defaults to an empty object. Responses echo the `id` if supplied.

```json
{
  "id": 1,
  "method": "set_enabled",
  "params": { "kind": "skills", "name": "example", "enabled": false }
}
```

Success is `{ok:true,data}`. Invalid input and operation errors use `{ok:false,error:string}`. A mutation can succeed in saving desired state while individual Agent writes fail. Read `report.issues` and the returned `snapshot` before reporting completion.

Each service instance serializes write operations. Writes reopen the library to pick up changes already saved by another client. Use one writer at a time across processes. `snapshot` also checks whether a changed `config.json` needs to be restored under the service lock. Keep one service alive across related discovery and installation calls so it can retain scan tokens and MCP descriptors.

## Shared data shapes

The exact JSON fields and serialization are defined in Go. [DTO definitions](../internal/core/protocol.go)

| Type                     | Fields and behavior                                                                                                                                                                                                                 |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Snapshot`               | `home`, `root`, `platform`, `version`, `agents`, `mcp`, `skills`, `foundMcp`, `foundSkills`, `issues`, optional `autoConfig` (`digest`, optional `theme`). The desktop also receives `instructions` and optional `conflicts` and `diagnostics`.                                |
| `Agent`                  | `id`, `name`, `home`, nullable `mcpPath` and `skillsPath`, `detected`, and `transports`. Assignment requires a detected, compatible Agent. The shared `agents` Skills target can be selected before its directory exists.           |
| `Server`                 | `name`, `transport` (`stdio`, `http`, `sse`), `command`, `args`, `env`, `url`, and `headers`. Responses normalize empty arrays and maps. Core responses provide real configuration values. Clients redact credentials for previews. |
| `McpEntry`               | `Server` fields plus `agents`, `enabled`, nullable `origin` and `states` by Agent ID.                                                                                                                                               |
| `SkillEntry`             | `name` is the unique installed name. Optional `sourceName` records the original name for an alias. Also includes `description`, `source` (null, GitHub repo/ref/path or local dir), `agents`, `enabled`, `hash`, `installed`, `updated` and `states` by Agent ID. |
| `FoundMcp`, `FoundSkill` | `{server:Server,agents:string[]}` and `{name,description,at:{agent,path}[]}` describe unmanaged resources found in Agent configurations.                                                                                            |
| `MutationResult`         | `{snapshot:Snapshot,report:{changed:number,issues:string[]},message:string,log?:string,theme?:string}`. The import operation may return `theme`.                                                                                    |

Per-Agent states are `on`, `off`, `paused`, `error`, or `unsupported:<reason>`. `on` confirms configuration on disk. Agent reload and MCP runtime health are handled by each Agent. Client errors and issues may include paths from the local machine.

## Resource library

`kind` is `mcp` or `skills`. Unless listed otherwise, these mutations return `MutationResult`.

| Method and params                              | Behavior                                                                                                                                                                        |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `snapshot {}`                                  | Read the library, unmanaged resources and observed Agent state. Apply new default backups as described below. Returns `Snapshot`.                                               |
| `save_server {server,agents,oldName?,origin?}` | Add or edit a server. `oldName` selects the entry to edit and allows renaming it. Editing retains the enabled state. The operation rejects unrelated unmanaged name collisions. |
| `set_agents {kind,name,agents}`                | Update assignments and retain the enabled state.                                                                                                                                |
| `set_enabled {kind,name,enabled}`              | Enable or pause a resource and retain its assignments.                                                                                                                          |
| `import {kind,name,keep?,groupDigest?}`         | Rescan unmanaged entries and bring the named resource into the library.                                                                                                         |
| `delete {kind,name}` / `clear {kind}`          | Remove one resource or all managed resources of a kind. Retract Siu-owned assignments and retain unmanaged resources and backups.                                               |
| `sync {}`                                      | Retry writing the current desired state to Agent configurations.                                                                                                                |
| `update {kind,name?}`                          | Update one resource, or all resources of that kind when `name` is omitted. Consult `report.issues` and `log` for individual failures.                                           |
| `batch_skills {names,action,agents?}`           | Apply one action to the selected Skills. Returns `MutationResult` with a required `items` array.                                                                                |

### Import conflicts

Desktop snapshots, Skill scans and manual JSON previews can return `conflicts`. Each item contains `{kind,name,agent,digest}` identifying an unmanaged destination, with optional redacted `localSummary`. Never send destination paths.

For desktop Agent imports, group snapshot conflicts by `{kind,name}`. All local candidates in a group share a `groupDigest` covering their identities, content and the current library entry including assignments and the on-disk Skill payload. When a managed entry exists, `librarySummary` describes that version with credentials redacted. Show the library entry, if present, alongside the local candidates. Submit `import {kind,name,keep,groupDigest}` with `keep` set to `"library"` or one candidate's Agent ID. Do not mix this form with `sourceDigest` or `resolutions`. A single unmanaged resource without a library entry still uses `import {kind,name}`.

Optional `localVersion` and `libraryVersion` show the Skill version declared in `SKILL.md` or a recognized version pinned in the MCP configuration. Desktop snapshots set `latestCandidate` to `"library"` or an Agent ID only when every candidate refers to the same Skill, package or image and one has a uniquely highest comparable version. For PyPI packages, only plain numeric releases qualify for ranking. Recognized prerelease and post-release pins remain visible without a `latestCandidate`. This ranking is local to the conflict group. It does not query registries or use modification times. Unversioned Skill summaries include the modification time of `SKILL.md` when available. All these fields are informational and leave conflict resolution unchanged.

The core rejects a changed group or overlapping write destinations and blocks local replacement while the managed entry has assignments outside the conflict group. Ask the user to adjust those assignments manually, then read a fresh snapshot. Before writing, the core also rejects a selected MCP configuration it cannot recreate after a pause or a selected Skill containing nested directory links or other files it cannot copy. The Skill root itself may be a link.

The selected local copy becomes managed and retains the library's enabled state. Other conflicting local copies are backed up, removed and unassigned. The core clears ownership of each successfully removed copy even if a later removal fails. A replaced managed MCP entry is saved under `backups/conflicts/library/` and a replaced managed Skill under `backups/skills/managed/`. Use the returned snapshot and report partial writes from `report.issues`.

For Skill installs, backup restores and legacy Agent imports, send `resolutions` as an array of conflict records with an added `action`. The core rejects duplicate, missing, stale and unrelated choices.

- `keep` leaves the local resource untouched and excludes that Agent from the assignment. `delete` removes the unmanaged copy and excludes the same assignment. `replace` uses the incoming resource on that Agent, subject to its enabled state. Replacements and deletions back up local resources under `backups/conflicts/<agent>/`. Check `report.issues` for partial writes.
- For legacy `import` requests with `resolutions`, use the matching snapshot conflicts for one kind and name. An existing library entry supplies the replacement. When several unmanaged copies exist without a managed entry, set `sourceDigest` to the chosen copy and supply resolutions only for the others.
- For `install_skills` include only conflicts for selected names and assigned Agents, including retained assignments for managed replacements. Installing a generated alias avoids existing names and requires no resolution for the original name.
- For desktop `import_config` resolve every conflict returned by `preview_config`. Automatic restores and terminal previews keep the existing collision policy.

### Batch Skills

```json
{
  "method": "batch_skills",
  "params": { "names": ["review", "format"], "action": "assign", "agents": ["codex"] }
}
```

`names` is a required nonempty array of Skill names. Each distinct name appears once in the result, in request order. `action` is `assign`, `unassign`, `pause`, `resume`, `update`, or `delete`. `assign` and `unassign` require a nonempty array of Agent IDs in `agents`. The service serializes the batch with other mutations and limits its writes to the selected Skills.

- `assign` adds targets to each Skill's current assignments. New targets must be compatible and detected, with the shared `agents` target available before its directory exists. `unassign` removes only the supplied IDs, including unavailable targets. Both preserve other assignments and the enabled flag.
- `pause` and `resume` set the enabled flag and preserve assignments. `delete` removes the entry from the library and withdraws Siu-owned links. Repeating these actions can retry an Agent write after the desired state was already saved.
- `update` refreshes only the named Skills and shares one download for each GitHub repository and ref. Skills without a source are skipped.

Each item supplies `name` and `message` as strings and one `status`. `done` means the Skill was changed. `skipped` means the desired state already held, the named Skill was already absent during deletion, or an update had no source or newer content. `failed` supplies the reason for a Skill failure, and the batch continues with the other Skills. `report.changed` counts changes written to Agent configurations, including repairs when the desired state already matched.

Read `report.issues` for write failures and issues observed in the `snapshot`. An item can fail during an Agent write after its desired state was saved. If saving the applied records fails, each Skill that reached synchronization is marked `failed` and includes the shared persistence error. Repeating a desired-state action reconciles Agent writes even when the desired state already matches. For a partially applied deletion, the Skill is already absent from the saved library, so use `sync` to retry withdrawal and finish cleaning up its payload. The payload is retained while an owned link still awaits withdrawal.

### Discovery and Skills

- `discover {kind,query,refresh?}` returns `{servers:MarketServer[],skills:MarketSkill[],warnings:string[],cached:boolean}`. An empty MCP query returns featured entries. A nonempty MCP query also searches the official Registry. Skills queries use skills.sh, with cached results when available. Check `warnings` for degraded results.
- `MarketServer` contains `id`, `title`, `description`, `publisher`, `homepage`, `server`, `inputs`, and `featured`. Each input contains `key`, `place` (`env`, `header`, or `arg`), `label`, `hint`, `secret`, `required`, and `format`. A `MarketSkill` contains `source`, `skillId`, `name`, `installs`, and `isOfficial`.
- `install_server {id,values,agents,name?}` returns `MutationResult`. Use a featured or previously discovered `id`. `values` maps input keys to strings. The core fills the retained descriptor and validates required values and compatible targets.
- `scan_skills {source}` accepts a GitHub `owner/repo`, a GitHub URL, or a local directory. Use a platform-native absolute path or an explicit local prefix such as `./` or `~/`. A local `SKILL.md` resolves to its directory. The result is `{token,source,skills:{name,description,path,installed,nameConflict?}[],conflicts?}`. `installed` matches the local directory or GitHub repository, ref and path. `nameConflict: true` warns of a matching name in the library or scan. The item can still be selected. Each service retains at most eight scans for up to 30 minutes.
- `install_skills {token,paths,agents,replacements?,resolutions?}` returns `MutationResult`. Select each retained path once. Each distinct source can be installed once. When a name is occupied, Siu assigns the next available suffix (`-2`, `-3`, …) to the library entry, Agent directory and installed copy’s YAML `name`. Use the installed name for subsequent mutations. To replace an existing managed Skill, supply a `replacements` array of `{path,name,hash}` with the selected scan path and exact installed name and hash. The previous files are backed up under `backups/skills/managed/`. The new source and payload inherit the enabled flag and existing assignments in addition to selected targets.
- `release_scan {token}` returns `{}` and frees temporary data. `skill_content {name}` returns `{content,path}` for a managed Skill's `SKILL.md` up to 1 MiB.
- `skill_version {name,latest?}` returns `{version?:string,hash:string}`. By default it reads the installed payload for the managed `name`. With `latest: true`, it reads the recorded local directory or GitHub repository, ref and path and follows the same moved-source rules as `update`. The lookup leaves the library, installed files and Agent configuration untouched.

  The optional `version` is the first nonempty, non-null scalar from the YAML front matter's top-level `version` or `metadata.version`. Compare the two `hash` values to detect changes even when `version` is omitted or unchanged. The hash covers relative file paths and contents, including companion files and the contents of file symlinks. It skips `.git` directories and directory symlinks. The source hash uses the alias name Siu would write to `SKILL.md`. A missing Skill, missing source, invalid recorded GitHub path, or unavailable payload produces a protocol error.

## Proxy settings

`proxy_settings {}` returns `ProxySettings`. `set_proxy_settings {proxy}` validates and atomically stores the policy in `<root>/proxy.json`. `ProxySettings` has `mode`, `url`, and `noProxy`. The default mode is `system`, with empty `url` and `noProxy`. Proxy credentials travel through the explicit settings methods and backup files.

- `system` uses `NO_PROXY` bypasses, then `HTTP_PROXY` or `HTTPS_PROXY` with `ALL_PROXY` as fallback, then the host's configured proxy endpoints on macOS or Windows. Lowercase environment variables are accepted. Linux uses the environment for system routing. For PAC/WPAD-only environments, provide an explicit proxy endpoint.
- `custom` accepts `http://`, `https://`, `socks5://`, or `socks5h://`, with optional percent-encoded credentials and a comma-separated bypass list of hostnames, IPs or CIDRs.
- `direct` uses a direct connection. Changes affect subsequent requests. The Docker daemon needs its own proxy configuration for image transfers.

[Proxy implementation](../internal/core/proxy.go)

## Backup transfer

All three methods take an absolute `path`. The format is `siu-gui-backup` v1 and includes desired MCP and Skills state, Skill files, source paths, and proxy policy, with optional desktop theme. It carries credentials and uses private atomic writes for exports. Limits are 128 MiB for the JSON, 64 MiB for decoded Skill files, and 20,000 files. [Backup implementation](../internal/core/backup.go) · [User guide](backup.md)

| Method and params             | Result and behavior                                                                                                                                                                                                                                                                      |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `export_config {path,theme?}` | `{path,mcpCount,skillCount}`. The permitted location within the library is `<root>/config.json`. Destinations in Agent MCP or Skills configuration are protected.                                                                                                                        |
| `preview_config {path}`       | `{path,digest,exportedAt,mcpCount,skillCount,issues,theme,conflicts?}`. `theme` can be `null`. Validate the backup and check for collisions. Keep the SHA-256 digest for import.                                                                                                                    |
| `import_config {path,digest,resolutions?}` | `MutationResult`. Verify the original file's digest, take a safety backup in `backups/config-*.json`, replace the managed state, and sync Agents. Preserve unrelated unmanaged resources. Local persistence failures roll back staged changes. Use `sync` to retry partial Agent writes. |

`snapshot` checks `<root>/config.json` and applies new or changed content using the same restore path. The shared `config.applied.json` receipt prevents reapplying an unchanged file. Exporting the default backup leaves the receipt untouched. Invalid files appear in `snapshot.issues`.

The terminal service omits instructions from snapshots and skips a top-level `instructions` field if present in an input backup. The digest still covers the original bytes. Current exports from both clients contain managed resources and omit instruction files. The desktop applies a restored theme if the backup includes one.

## Desktop-only calls

The desktop `instructions` snapshot array lists user-level Markdown files as `{id,agent,name,path,status,issue?}`. Status is `available`, `disabled`, `missing`, or `unavailable`.

- `instruction_content {id}` returns `{content,revision}` for an `available` or `disabled` UTF-8 file up to 1 MiB.
- `save_instruction {id,content,revision?}` returns `MutationResult`. Omit `revision` to create a `missing` file. Supply it when editing an `available` or `disabled` file (preserving its disabled state) to detect concurrent changes.
- `set_instruction_enabled {id,enabled}` returns `MutationResult`. Disabling renames `<path>` to `<path>.siu-disabled`. Enabling restores the original name. Siu retargets other managed instruction symlinks that depend on the moved entry, including disabled links. Disabling fails if agents read the exact same directory entry or if preserving access would require changing an unmanaged link. A shared entry disabled by an earlier version can still be restored for both agents.
- `delete_instruction {id}` returns `MutationResult`. Deletes the active or `.siu-disabled` file. Deleting a symlink removes the link itself. The core protects entries another managed instruction still depends on and resolves IDs against the currently supported files.

The generated mygo client also exposes native helpers for picking a directory, choosing an import file or export destination, opening an existing path or an HTTP(S) URL, reading app info, and setting the desktop theme. Dialog cancellation returns an empty path. [Generated client](../src/mygo.ts)
