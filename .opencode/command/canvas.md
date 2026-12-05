---
description: "Create visual art, posters, and designs as PNG/PDF using design philosophy"
argumentHint: "<prompt>"
---

# /canvas

Generate original visual designs using the **Canvas Design** skill. Creates `.png` and `.pdf` artifacts with intentional aesthetic direction — never copies existing artists' work.

## Usage

```
/canvas "Minimalist poster for a tech conference, dark theme, geometric shapes, accent color teal"
/canvas "Album cover for ambient electronic music, ethereal atmosphere, muted palette"
/canvas "Landing page hero illustration: abstract data visualization, clean lines, corporate blue"
```

## Parameters

| Option | Description |
|--------|-------------|
| `--format png|pdf|both` | Output format (default: png) |
| `--width <px>` | Canvas width (default: 1920) |
| `--height <px>` | Canvas height (default: 1080) |
| `--output <path>` | Save path (default: ./canvas-output/) |

## Examples

```bash
# Poster design
/canvas "Conference poster: 'RustConf 2026', systems programming aesthetic, monospace font, circuit board motifs" --format both

# Social media asset
/canvas "Twitter header for developer tool: code snippets fading into clouds, sunrise gradient, 1500x500" --width 1500 --height 500

# Illustration
/canvas "Isometric illustration of microservices architecture, pastel colors, cute style" --output ./assets/microservices.png
```

## Notes

- Generates **original designs** — no copyright concerns
- Applies design principles: hierarchy, contrast, alignment, repetition
- Outputs are print-ready (300 DPI for PDF)
- Use descriptive prompts: mood, style, colors, composition, typography