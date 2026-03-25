# CLAUDE.md

## Project Overview

**Shortcut** is a CLI tool for scaffolding new projects from customizable templates. It reads a `shortcut.json` configuration from a template directory, prompts users for variable values, renders template files using Go's `text/template` package, and optionally initializes a git repository.

Language: Go (standard library only, no external dependencies)
Module: `github.com/rafamoreira/shortcut`
Go version: 1.24

## Repository Structure

```
shortcut/
├── main.go                         # All application logic (~226 lines)
├── main_test.go                    # Full test suite (~500 lines)
├── go.mod                          # Module definition
└── templates/
    └── go-project/
        ├── shortcut.json           # Template metadata + variable definitions
        └── template/
            ├── .gitignore.tmpl     # Rendered template file (dotfile)
            └── go.mod.tmpl         # Rendered template file
```

## Key Concepts

### Template Files vs Static Files
- Files with a `.tmpl` extension are processed as Go templates. The `.tmpl` extension is stripped in the output.
- Files without `.tmpl` are copied verbatim.
- Go template syntax (`{{ .VarName }}`) works in both file **content** and **filenames**.

### Template Configuration (`shortcut.json`)
Each template directory must contain a `shortcut.json`:
```json
{
  "name": "template-name",
  "variables": [
    {"name": "VarName", "prompt": "Human-readable prompt", "default": "optional-default"}
  ]
}
```

### CLI Usage
```bash
shortcut <template-dir> [output-dir]
```
- `template-dir`: path to a directory containing `shortcut.json` and a `template/` subdirectory
- `output-dir`: destination for rendered output (default: current directory)

## Core Functions (`main.go`)

| Function | Purpose |
|---|---|
| `main()` | Orchestrates: load config → prompt variables → render templates → init git |
| `loadConfig(path)` | Reads and parses `shortcut.json` |
| `promptVariables(config)` | Reads stdin, calls `promptVariablesFrom` |
| `promptVariablesFrom(config, reader)` | Prompts for each variable; uses default if input is empty; falls back to variable name if no default |
| `renderTemplate(srcDir, dstDir, vars)` | Walks `srcDir`, renders/copies files into `dstDir` |
| `renderString(tmpl, vars)` | Renders a string through `text/template` with `Option("missingkey=error")` |
| `initGitRepo(dir)` | Runs `git init` + `git add -A` + initial commit (bypasses gpg signing) |

## Data Structures

```go
type Variable struct {
    Name    string `json:"name"`
    Prompt  string `json:"prompt"`
    Default string `json:"default"`
}

type TemplateConfig struct {
    Name      string     `json:"name"`
    Variables []Variable `json:"variables"`
}
```

## Development Workflows

### Build
```bash
go build ./...
```

### Run Tests
```bash
go test ./...
go test -v ./...          # verbose
go test -run TestName ./... # single test
```

### Run Locally
```bash
go run main.go templates/go-project ./output-dir
```

## Testing Conventions

Tests live in `main_test.go` and use only the standard `testing` package.

- Each test function follows `TestFunctionName` naming.
- Temporary directories created with `t.TempDir()` for isolation (auto-cleaned).
- Helper `tempFileWithContent(t, content)` creates temp files.
- Helper `contains(slice, item)` checks string slice membership.
- Helper `searchString(t, path, substring)` reads a file and asserts it contains a substring.
- `TestReferenceTemplate` is an integration test that exercises the bundled `go-project` template end-to-end.

When adding new features, add corresponding test cases to `main_test.go`. Cover both success paths and error paths (missing files, invalid JSON, missing template variables, etc.).

## Code Conventions

- **Error handling:** propagate errors up; `main()` prints to `os.Stderr` and exits with code 1.
- **Template strictness:** `renderString` uses `missingkey=error` — templates must have all variables resolved.
- **File permissions:** `renderTemplate` preserves source file permissions on output files.
- **No external dependencies:** keep the standard library only.
- **Functional style:** pure functions with explicit inputs/outputs; avoid global state.
- **Git commits:** use `-c commit.gpgsign=false` when running git programmatically to avoid GPG errors.

## Adding a New Template

1. Create `templates/<name>/shortcut.json` with the template metadata and variable list.
2. Create `templates/<name>/template/` and add files. Use `.tmpl` extension for files that need variable substitution.
3. Add an integration test in `main_test.go` similar to `TestReferenceTemplate`.

## Adding a New Feature

1. Implement in `main.go` following the existing functional style.
2. Add unit tests in `main_test.go`.
3. Keep the `main()` flow clean — delegate logic to named functions.
