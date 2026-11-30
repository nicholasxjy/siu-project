# Siu

Manage Model Context Protocol (MCP) servers and Skills for your coding agents in one local library. The desktop app shows which agents have each resource configured. The terminal app, `siu-tui`, also works over SSH. Both clients use the same library as [upstream Siu](https://github.com/nicholasxjy/siu).

[Download the latest release](https://github.com/nicholasxjy/siu-project/releases/latest) · [Changelog](CHANGELOG.md)

![Siu’s MCP library in light mode, showing server assignments across coding agents](docs/images/mcp-light.png)

<details>
<summary>Skills library and bulk actions</summary>

![Siu’s Skills library in dark mode, with two Skills selected and the bulk action toolbar visible](docs/images/skills-dark.png)

</details>

## Install

Choose the package for your OS and CPU (`arm64` for Apple Silicon, `x64` for Intel Macs). Both clients use a Simplified Chinese interface.

| Platform | Desktop (`siu-project_`) | Terminal (`siu-tui_`) |
| --- | --- | --- |
| macOS | `.dmg` or Universal `.zip` | `.tar.gz` |
| Windows | `_setup.exe` | `.zip` |
| Linux | `.deb` or `.tar.gz` (requires GTK 3 and WebKitGTK 4.1) | `.tar.gz` |

To use the terminal app, extract the archive and run `./siu-tui` (`.\siu-tui.exe` in PowerShell). From a source checkout, run `go run ./cmd/siu-tui`.

## Manage your library

- **MCP servers.** Search the MCP Registry, import an agent’s existing configuration, or add a stdio, HTTP, or SSE server manually. Assign it to agents such as Claude Code, Codex, Gemini CLI, and Cursor. The matrix shows where Siu successfully wrote the configuration.
- **Skills.** Install from GitHub, a local folder, or skills.sh. On desktop, select several Skills to assign, pause, or update them together.
- **Agent instructions.** On desktop, edit or toggle user-level files such as `AGENTS.md` and `CLAUDE.md`.

Siu stores its library in `~/.siu` by default. Set `SIU_HOME` to use a different directory. When sharing a library, use one client at a time for writes.

To move your setup to another machine, export a JSON backup, then preview and restore it on the destination. Keep the file private because it contains plaintext MCP and proxy credentials. [Backup and restore guide](docs/backup.md)

[Build from source](docs/building.md) · [Testing](docs/verification.md) · [Go core protocol](docs/protocol.md)

[MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
