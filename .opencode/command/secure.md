---
description: "Security audit & vulnerability review for codebases, APIs, services, CLI tools"
argumentHint: "[target] [--focus <area>] [--depth quick|full]"
---

# /secure

Security guidance and vulnerability review using the **Security Audit** skill. Covers codebases, APIs, services, CLI tools, libraries, and daemons.

## Usage

```
/secure .
/secure ./src/api --focus auth,input-validation --depth full
/secure https://api.example.com --type api --output ./security-report.md
```

## Targets

| Target | Example |
|--------|---------|
| Local path | `.` `./src` `./packages/api` |
| GitHub repo | `github:owner/repo` `github:owner/repo#branch` |
| URL | `https://api.example.com` `wss://ws.example.com` |
| Container | `docker:image:tag` |

## Focus Areas

| Area | Checks |
|------|--------|
| `auth` | Authentication, session mgmt, JWT, OAuth |
| `input-validation` | XSS, SQLi, path traversal, deserialization |
| `secrets` | Hardcoded keys, env leakage, .gitignore |
| `dependencies` | CVE scanning, license, supply chain |
| `headers` | CSP, HSTS, CORS, permissions-policy |
| `crypto` | Weak algorithms, key mgmt, RNG |
| `permissions` | Least privilege, RBAC, file perms |

## Options

| Option | Description |
|--------|-------------|
| `--focus <list>` | Comma-separated focus areas (default: all) |
| `--depth quick|full` | Scan depth (default: quick) |
| `--type code|api|container|infra` | Target type (auto-detected) |
| `--output <path>` | Report path (default: stdout) |
| `--format md|json|sarif` | Output format (default: md) |
| `--fail-on <level>` | Exit code: `critical`, `high`, `medium`, `low` |

## Examples

```bash
# Quick codebase scan
/secure . --depth quick --output ./security-quick.md

# Full API audit with SARIF for GitHub
/secure https://api.example.com --type api --depth full --format sarif --output ./api-scan.sarif

# Focus on auth + secrets in specific package
/secure ./packages/auth --focus auth,secrets --depth full

# CI gate: fail on high+
/secure . --fail-on high
```

## Notes

- **Full workflow** only runs for explicit audit/pen-test requests
- Quick mode: static analysis + dependency check (~30s)
- Full mode: adds dynamic checks, threat modeling, exploit paths
- Produces actionable findings with severity, location, remediation
- SARIF output integrates with GitHub Code Scanning