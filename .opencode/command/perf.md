---
description: "Analyze web performance using Chrome DevTools — Core Web Vitals, Lighthouse, network waterfall"
argumentHint: "<url> [--metrics <list>] [--output <path>]"
---

# /perf

Run web performance audits using the **Web Perf** skill (Chrome DevTools MCP). Measures Core Web Vitals (LCP, INP, CLS), supplementary metrics (FCP, TBT, Speed Index), render-blocking resources, layout shifts, caching, and accessibility.

## Usage

```
/perf https://example.com
/perf https://app.example.com --metrics lcp,inp,cls,tbt
/perf https://staging.example.com --output ./perf-report.html --budget ./budget.json
```

## Metrics

| Metric | Description | Good Threshold |
|--------|-------------|----------------|
| `lcp` | Largest Contentful Paint | ≤ 2.5s |
| `inp` | Interaction to Next Paint | ≤ 200ms |
| `cls` | Cumulative Layout Shift | ≤ 0.1 |
| `fcp` | First Contentful Paint | ≤ 1.8s |
| `tbt` | Total Blocking Time | ≤ 200ms |
| `si` | Speed Index | ≤ 3.4s |
| `ttfb` | Time to First Byte | ≤ 800ms |

## Options

| Option | Description |
|--------|-------------|
| `--metrics <list>` | Comma-separated metrics (default: all CWV) |
| `--device mobile|desktop` | Emulation (default: mobile) |
| `--throttling <preset>` | Network: `fast3g`, `slow3g`, `offline`, `none` |
| `--runs <n>` | Number of runs for median (default: 3) |
| `--output <path>` | HTML report path |
| `--budget <path>` | JSON budget file for pass/fail |
| `--trace` | Save Chrome trace (.json) |

## Budget File Example

```json
{
  "lcp": 2500,
  "inp": 200,
  "cls": 0.1,
  "tbt": 200,
  "fcp": 1800
}
```

## Examples

```bash
# Full audit with budget
/perf https://myapp.com --budget ./performance-budget.json --output ./audit.html

# Mobile-only, specific metrics
/perf https://shop.example.com --device mobile --metrics lcp,cls,si --runs 5

# Debugging: save trace for Chrome DevTools
/perf https://api.example.com --trace --output ./trace.json
```

## Notes

- Uses real Chrome via DevTools Protocol (not synthetic)
- Biases toward current Chrome DevTools documentation
- Reports include waterfall, flame chart, and filmstrip
- Budget failures exit with code 1 (CI-friendly)