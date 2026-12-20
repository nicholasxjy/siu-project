# Changelog

## 1.1.0

- Simplified MCP and Skill imports. Compare the library copy with each Agent’s local version and choose one to keep. Siu highlights the newest version when all copies can be compared. It backs up the other conflicting copies before removing them.
- Added checks that stop an import if a copy has changed since preview, Agents share a destination, or Siu cannot preserve the selected configuration or files. Siu also prompts you to adjust other Agent assignments before replacing a library entry they use.
- Fixed Windows imports of Skills linked through directory junctions, including chains of links.

## 1.0.0

- Redesigned the desktop workspace with a unified drawer for adding and importing resources, and adaptive matrix and list views for managing Agent assignments.
- Added an attention drawer and inline diagnostics that show which resources and Agents need attention when synchronization or configuration fails.
- Improved import conflict choices with redacted summaries of local configurations, and reorganized Agent instructions into a split view for browsing and editing files.

## 0.0.12

- Added per-Agent conflict choices when adding Skills, importing local MCP services or Skills, and restoring a JSON backup. Keep, replace, or remove an unmanaged copy from the import dialog. Siu backs up local resources before replacing or removing them.
- Improved Skill previews with GitHub Flavored Markdown tables, task lists, and strikethrough. YAML metadata is collapsible, and wide code blocks and tables scroll inside the detail pane.
- Updated the desktop runtime to MyGO 1.0.0-beta.10.

## 0.0.11

- Added installed and latest versions to desktop Skill details. Siu flags available updates from the recorded source, including changes to supporting files when the declared version stays the same. Skills without a declared version display a short revision hash.

## 0.0.10

- Added multi-select to the desktop Skills library. Select several Skills to assign or unassign Agents, enable, disable, update, or delete them together. Each Skill reports its own result. (#8)
- Added support for installing same-name Skills from different sources. Siu gives each additional copy a unique name such as `pdf-2` and keeps it linked to its own source for updates.
- Fixed shared instruction files so disabling one Agent’s instructions preserves access for other Agents that use the file through managed symlinks. (#7)

## 0.0.9

- Added a desktop toggle to disable and re-enable user-level Agent instruction files. Disabled files stay editable in Siu, and re-enabling restores them for the Agent.

## 0.0.8

- Added `siu-tui` for managing MCP services and Skills from a terminal or over SSH, with the shared Siu resource library, Agent assignments, proxy settings and portable backups. Standalone archives cover macOS, Windows and Linux on x64 and ARM64.
- Disabled autocorrect in desktop configuration fields to preserve typed commands, paths and identifiers.
- Renamed the GitHub repository to `siu-project` and updated the desktop app’s links. Desktop downloads now use the `siu-project_` prefix, and v1 backups remain compatible with earlier releases and upstream Siu.

## 0.0.7

- Added a resource library page for managing user-level Agent instruction files such as `AGENTS.md`, `CLAUDE.md`, and `GEMINI.md`. View each file’s path and status, create or edit its Markdown, and confirm the path before deleting it. Saving preserves your draft if the file changed on disk. (#4)
- Redesigned the MCP and Skills workspace with quick status filters, easier access to unmanaged resources, and Agent assignments in the inspector. Updated discovery, Agents, and settings to match. (#3)
- Switched the desktop app to an in-process Go core and MyGO 0.10.0, removing the separate Rust executable from desktop packages. (#3)

## 0.0.6

- Improved resource management with sticky matrix headers and resource names, one shared Agent header for grouped Skills, clearer filtering and details that follow the visible results.
- Added an accessible detail drawer for compact windows, kept primary actions available on narrow screens, and improved typography, spacing and settings navigation.
- Streamlined discovery around search and results, with loading skeletons and clearer category states.
- Added official Agent icons with theme-aware colors across navigation, allocation matrices and detail panels.
- Automated macOS Universal ZIP packaging and included it in release validation and SHA-256 checksums.

## 0.0.5

- Updated desktop integration to MyGO 0.8.3, with generated typed bindings for backend requests, native file dialogs, theme changes and external links.
- Refreshed bundled frontend, Rust and Go dependencies and their license notices.
- Added a macOS Universal ZIP for Apple Silicon and Intel Macs alongside platform installers and SHA-256 checksums.

## 0.0.4

- Export the managed setup as one portable JSON file containing MCP definitions and credentials, embedded Skills files and executable flags, enabled states, Agent assignments, proxy settings and the desktop theme.
- Preview and restore backups from settings, with a safety backup before replacement, path rebasing on the destination, protection for unmanaged resources and rollback on local persistence failures.
- Restore a new or changed `~/.siu/config.json` (or `$SIU_HOME/config.json`) at startup and refresh. Share the applied digest with the siu CLI so later local edits survive refreshes and restarts.
- Reuse the siu CLI backup core and verify imports in both directions. Preserve the current desktop theme when importing a CLI backup without a theme.
- Cover portable files, binary assets, script permissions, recovery records and cross-platform path handling with regression tests.
- Include macOS ARM64, Intel and Universal installers alongside Windows and Linux x64/ARM64 packages, with SHA-256 checksums for every download.

## 0.0.3

- Redesign the application icon around an S-shaped route connecting a resource module to an Agent, with an iris-blue tile, mint accent and transparent corners.
- Use the same SVG design for the desktop icon, in-app brand and browser favicon; package native macOS, Windows and Linux icon sizes from the 1024px PNG.
- Generate the PNG directly from the SVG with `bun run generate:icon`, keeping future icon changes consistent across all surfaces.

## 0.0.2

- Follow native system proxies by default, including proxy environment variables and native PAC/WPAD resolution on macOS and Windows.
- Add persistent network settings for system, manual HTTP/HTTPS/SOCKS5, and direct connections, with authentication and hostname/IP/CIDR bypass rules. Saved changes apply to subsequent requests without restarting.
- Apply the same proxy policy to GitHub Skill downloads, MCP Registry, skills.sh, npm, and PyPI. Re-evaluate routing after redirects and separate connection pools when proxies change.
- Bound stalled downloads with a complete-request deadline and limited worker capacity, so a blocked response body cannot leave a Skill update loading indefinitely.
- Release failed update dialogs promptly while refreshing actual state in the background, preserve error details, and reject stale recovery responses.
- Extend local proxy, protocol, UI, and live-source coverage, and update bundled desktop dependency licenses. Docker image transfers still require Docker engine proxy configuration.

## 0.0.1

Initial desktop release, built with mygo, React, and the siu Rust core.

- Manage MCP services and Skills in a Chinese desktop interface with light and dark themes.
- Detect installed Agents and assign resources through a resource × Agent matrix.
- Add and import MCP configurations, preserve individual arguments and credentials, and preview redacted configuration.
- Scan local folders and GitHub repositories for Skills; install, update, pause, restore, and remove them.
- Discover MCP servers through the official Registry and Skills through skills.sh, with persistent MCP Registry cache fallback.
- Preserve unrelated Agent settings, back up existing configuration, and report actual synchronization failures for retry.
- Package macOS, Windows, and Linux builds for x64 and ARM64, with platform-specific asset names and SHA-256 checksums.

See [verification.md](docs/verification.md) for local validation and [GitHub Actions](https://github.com/nicholasxjy/siu-project/actions/workflows/build.yml) for release build results.
