---
description: "Create architecture, workflow, sequence, data-flow, and state diagrams as standalone HTML with SVG"
argumentHint: "[description | mermaid code | file path]"
---

# /archify

Generate polished diagrams using the **Archify** skill. Produces explorable standalone HTML with inline SVG, dark/light themes, optional trace motion, and export to PNG/JPEG/WebP/SVG/WebM.

## Usage

```
/archify "User authentication flow with OAuth2, JWT refresh, and MFA"
/archify "sequenceDiagram\n  Alice->>Bob: Hello\n  Bob-->>Alice: Hi"
/archify ./docs/architecture.mmd
```

## Input Types

| Type | Example |
|------|---------|
| Plain language | `"Microservices architecture with API gateway, auth service, and event bus"` |
| Mermaid flowchart | `"flowchart TD\n  A[Start] --> B{Decision}\n  B -->|Yes| C\n  B -->|No| D"` |
| Mermaid sequence | `"sequenceDiagram\n  Client->>Server: Request\n  Server-->>Client: Response"` |
| Mermaid state | `"stateDiagram-v2\n  [*] --> Active\n  Active --> [*]"` |
| File path | `./diagrams/system.mmd` |

## Options

- `--theme light|dark|auto` — Color theme (default: auto)
- `--motion` — Enable trace animation
- `--output <path>` — Save to file instead of preview
- `--format html|png|jpg|webp|svg|webm` — Export format (default: html)

## Examples

```bash
# From description
/archify "Kubernetes deployment with ingress, services, pods, and HPA"

# From Mermaid file
/archify ./docs/data-pipeline.mmd --output ./diagrams/pipeline.html

# Sequence diagram with motion
/archify "sequenceDiagram\n  Browser->>CDN: GET /app.js\n  CDN-->>Browser: JS bundle" --motion

# Export as PNG
/archify "flowchart LR\n  A[Load] --> B[Transform] --> C[Store]" --format png --output diagram.png
```

## Notes

- Accepts plain-language requirements — Archify converts to Mermaid internally
- Inspects repository code when diagram must reflect real implementation
- Output is a single self-contained HTML file (no external dependencies)
- Dark/light theme respects system preference by default