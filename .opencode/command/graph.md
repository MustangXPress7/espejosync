---
description: "Build, query, and explore codebase knowledge graph — architecture, dependencies, patterns"
argumentHint: "[query] [--build] [--focus <area>]"
---

# /graph

Codebase intelligence using the **Graphify** skill. Builds a persistent knowledge graph with god nodes, community detection, and query/path/explain tools.

## Usage

```
/graph "How does authentication work?"
/graph --build --focus arch
/graph "trace request from API gateway to database" --path
```

## Commands

| Command | Description |
|---------|-------------|
| `/graph --build` | Build/update knowledge graph from codebase |
| `/graph "<question>"` | Query graph with natural language |
| `/graph --path "<from>" "<to>"` | Find paths between nodes |
| `/graph --explain "<node>"` | Explain a component/concept |
| `/graph --communities` | Show detected communities/modules |

## Build Options

| Option | Description |
|--------|-------------|
| `--focus tech|arch|quality|concerns` | Analysis focus (default: all) |
| `--include <glob>` | Files to include (default: **/*) |
| `--exclude <glob>` | Files to ignore (default: node_modules, .git, dist) |
| `--incremental` | Update only changed files |

## Query Options

| Option | Description |
|--------|-------------|
| `--path <from> <to>` | Shortest path between symbols/files |
| `--explain <symbol>` | Deep dive on function/class/module |
| `--impact <symbol>` | What breaks if this changes |
| `--owners <symbol>` | Who owns/maintains this |
| `--format text|json|mermaid` | Output format |

## Examples

```bash
# Initial build (run once, then incrementally)
/graph --build --focus arch

# Incremental update after changes
/graph --build --incremental

# Architecture questions
/graph "What are the main modules and their boundaries?"
/graph "Show me the data flow from user input to database"

# Dependency analysis
/graph --path "AuthService" "UserRepository"
/graph --impact "PaymentProcessor" --format mermaid

# Code exploration
/graph --explain "useAuth hook"
/graph --owners "billing/*"

# Community detection
/graph --communities --format json
```

## Graph Location

- Graph data: `.planning/graphs/graphify-out/`
- Index: `.planning/graphs/graphify-out/index.json`
- Communities: `.planning/graphs/graphify-out/communities.json`

## Notes

- First build takes 30-120s depending on codebase size
- Incremental updates are fast (~5s)
- Queries work offline once graph is built
- Mermaid output can be piped to `/archify` for diagrams
- Integrates with GSD planning (`gsd-graphify` skill)