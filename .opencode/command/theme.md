---
description: "Apply themes to artifacts — slides, docs, reports, HTML pages — with 10 presets or custom"
argumentHint: "<target> [--theme <name>] [--output <path>]"
---

# /theme

Style artifacts using the **Theme Factory** skill. Applies cohesive color schemes, typography, and spacing to slides, documents, reports, HTML landing pages, and more.

## Usage

```
/theme ./presentation.html --theme dark
/theme ./report.md --theme github --output ./report-styled.html
/theme ./landing.html --custom '{"primary":"#6366f1","font":"Inter"}'
```

## Preset Themes

| Theme | Vibe | Best For |
|-------|------|----------|
| `default` | Clean, neutral | General docs |
| `dark` | Dark mode, high contrast | Dev presentations |
| `github` | GitHub-inspired | Technical docs |
| `vercel` | Minimal, geometric | Landing pages |
| `linear` | Sharp, modern | Product specs |
| `notion` | Warm, readable | Internal wikis |
| `stripe` | Polished, trust | Marketing pages |
| `mono` | Monospace, technical | API references |
| `solarized` | Low contrast, easy eyes | Long-form reading |
| `dracula` | Popular dark | Code-heavy content |

## Options

| Option | Description |
|--------|-------------|
| `--theme <name>` | Preset theme (default: default) |
| `--custom <json>` | Custom theme object |
| `--output <path>` | Output file (default: in-place for HTML, .themed.html for others) |
| `--format html|pdf|pptx` | Export format (default: html) |
| `--dark-mode` | Force dark variant |
| `--font <name>` | Override font family |

## Custom Theme Schema

```json
{
  "primary": "#6366f1",
  "secondary": "#06b6d4",
  "background": "#ffffff",
  "surface": "#f8fafc",
  "text": "#0f172a",
  "textMuted": "#64748b",
  "border": "#e2e8f0",
  "font": "Inter",
  "fontMono": "JetBrains Mono",
  "radius": "0.5rem",
  "spacing": "1rem"
}
```

## Examples

```bash
# Theme a Markdown report as HTML
/theme ./analysis.md --theme linear --output ./analysis.html

# Custom brand theme for landing page
/theme ./index.html --custom '{"primary":"#7c3aed","font":"Space Grotesk"}' --output ./branded.html

# Dark mode slides for conference
/theme ./slides.md --theme dark --format pdf --output ./slides-dark.pdf

# Apply to multiple files
for f in ./docs/*.md; do /theme "$f" --theme github --output "./themed/$(basename "$f" .md).html"; done
```

## Notes

- Input: HTML, Markdown, or plain text
- Output: Self-contained HTML (CSS inlined) or PDF/PPTX
- Preserves semantic structure — only styles change
- Custom themes merge with preset (override only what you need)