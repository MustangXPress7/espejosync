# EspejoSync

<img src="logo.png" alt="EspejoSync logo" width="120" align="right" />

**Language: [Español](README.md) · English**

**A custody network for teams working with large files.**

A project has an **authority** (who decides) and a **custodian** (who stores and serves the data 24/7). Collaborators work in their **workspace** and send **changes** to the custodian, which **parks** them until the authority decides.

Built for video and media (files of tens of GB), but works with any type of file. **Reading 24/7. Writing with a referee.**

![Release](https://img.shields.io/github/v/release/MustangXPress7/espejosync?include_prereleases&label=release)
![License](https://img.shields.io/badge/license-MIT-green)
![Platforms](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-blue)

![EspejoSync dashboard](docs/screenshots/dashboard.png)

## Download

**[⬇ Download the latest version](https://github.com/MustangXPress7/espejosync/releases/latest)**

| Platform | Recommended file | Notes |
|---|---|---|
| Windows (64-bit) | `espejosync-...-windows-amd64.exe` | Double-click. |
| macOS (Apple Silicon) | `espejosync-...-darwin-arm64.dmg` | Open the DMG and drag `EspejoSync.app` to Applications. |
| macOS (Intel) | `espejosync-...-darwin-amd64.dmg` | Open the DMG and drag `EspejoSync.app` to Applications. |
| macOS (Homebrew) | `brew install --cask mustangxpress7/tap/espejosync` | Recommended channel on macOS. |
| Linux (64-bit) | `espejosync-...-linux-amd64.AppImage` | `chmod +x` and run it. |
| Linux (ARM64) | `espejosync-...-linux-arm64.AppImage` | `chmod +x` and run it. |

> Files with no extension and the `.sha256` files in the release are for the built-in updater/verification. To install, use the files in the table.

**Quick links:** [Quick start](#quick-start) · [Basic usage](#basic-usage) · [Network and remote access](#network-and-remote-access) · [Security](#security) · [Documentation](#documentation) · [Development](#development) · [Changelog](CHANGELOG.md)

## 30-second model

| Role | What it does |
|---|---|
| **Authority** | Project owner. Decides what gets in, who can, and with what scope. |
| **Custodian** | Stores the bytes and serves them 24/7. Can be the owner's PC or a server. **Does not approve content.** |
| **Collaborator** | Works in their space and proposes changes. Their copy and their versions are theirs. |
| **Operator** | Administers the instance (master password, users, network). Does not approve other people's projects. |

- **Project** = chain of custody: authority → custodian → collaborators.
- **Parking** = durable queue of changes. If the recipient is not there, the change waits; it is not lost.
- **Workspace** = the collaborator's local copy, with their versions and rejected changes.
- **Connection** = mutual link by QR or link. **Grant** = the authority's permission over that connection.

Change states: `draft → parked → applied`, with `rejected` and `expired` as exits. `parked` is not "sent"; `applied` is not "approved by the collaborator".

## Quick start

### Windows

1. Download `espejosync-...-windows-amd64.exe` from the [latest release](https://github.com/MustangXPress7/espejosync/releases/latest).
2. Run it (double-click or terminal).
3. Open the interface (by default `http://localhost:9595/`, or the port you pass with `--port`).
4. Complete the initial setup: master password, name and network mode.

Default local data: `./data/` and `./espejosync.db` next to the executable.

### macOS

1. Download the `.dmg` for your architecture from the [latest release](https://github.com/MustangXPress7/espejosync/releases/latest), or install with Homebrew:
   ```bash
   brew install --cask mustangxpress7/tap/espejosync
   ```
2. Open `EspejoSync.app`.
3. Open `http://localhost:9595/` and complete the initial setup.

> macOS note: the app is not notarized (ad-hoc signature). If Gatekeeper blocks it, use right-click → Open the first time.

### Linux (amd64)

1. Download `espejosync-...-linux-amd64.AppImage` from the [latest release](https://github.com/MustangXPress7/espejosync/releases/latest).
2. Make it executable and run it:
   ```bash
   chmod +x espejosync-*-linux-amd64.AppImage
   ./espejosync-*-linux-amd64.AppImage
   ```
3. Open `http://localhost:9595/` and complete the initial setup.

> Linux notes: the AppImage requires GTK3/AppIndicator3 on the system. If there is no FUSE/libfuse2, you can start it with `--appimage-extract-and-run`. The amd64 AppImage requires glibc >= 2.39 (Ubuntu 24.04+ or equivalent); the arm64 AppImage is published for compatible Linux arm64. See the release notes for details.

### Isolated local test (from source)

```powershell
.\iniciar.bat
# or
.\iniciar.ps1
```

Starts at `http://localhost:9091/` with test data (`./data-test/`, `./espejosync-test.db`), without touching real data.

## Basic usage

1. **Create a project**: dashboard → `+ New → project`.
2. **Connect**: add a contact by DID/link or share a server.
3. **Grant access**: the authority grants a grant (section and `ro`/`rw` role).
4. **Send changes**: the collaborator works in their space and sends.
5. **Decide**: the authority approves or rejects; the change stays in parking until the decision.
6. **Receive**: the collaborator pulls and keeps their local copy.

## Network and remote access

- **LAN**: supported in beta. The server listens on `0.0.0.0`; check the system firewall.
- **Tailcat**: recommended remote path in beta (embedded WireGuard, no account and no open ports).
- **Alternative tunnels (Cloudflare/FRP/relay/UPnP)**: removed from the beta surface. In beta the supported remote path is Tailcat and the local one is LAN.

## Security

- Do not open public issues for vulnerabilities: see [SECURITY.md](SECURITY.md).
- EspejoSync does not encrypt the database at rest; protect the device it runs on.
- Use a strong master password.
- Enable TLS if you expose the node outside the LAN.
- Do not leave tunnels active longer than necessary.

## Documentation

| Document | What for |
|---|---|
| [Releases](https://github.com/MustangXPress7/espejosync/releases) | Downloads, release notes and checksums |
| [PRODUCT.md](PRODUCT.md) | Product model and scope |
| [INVARIANTS.md](INVARIANTS.md) | Engineering invariants |
| [docs/API.md](docs/API.md) | Endpoint reference (source of truth: `internal/server/routes.go`) |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Architecture vision |
| [CONTRIBUTING.md](CONTRIBUTING.md) | How to contribute/report |
| [SECURITY.md](SECURITY.md) | How to report vulnerabilities |
| [CHANGELOG.md](CHANGELOG.md) | Changes by version |

> Note: `PRODUCT.md` and `INVARIANTS.md` are normative and are currently only available in Spanish.
>
> Note: the repository may contain internal working documents (planning/diagnostics). The public entry point is this README.

## Development

Requirements to build from source:

- Go `1.27` (see `go.mod`).
- Node.js + npm only if you modify `web/static` (`npm run build`).
- No Go or Node required to run the published binaries.

```bash
go build -o espejosync.exe .
```

Frontend (only if you modify `web/static`):

```bash
npm run build
```

Tests:

```bash
go test ./...
npm test
```

Main configuration/flags: `--host`, `--port`, `--storage`, `--db`, `--config`, `--headless`, `--console`.

## License

[MIT](LICENSE.md)
