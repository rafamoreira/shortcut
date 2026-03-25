# shortcut

A minimal CLI tool for scaffolding new projects from templates.

## Usage

```bash
shortcut <template-dir> [output-dir]
```

- `template-dir` — path to a directory containing a `shortcut.json` config and a `template/` subdirectory
- `output-dir` — where the rendered project is created (defaults to the current directory)

You will be prompted for any variables defined in the template. Press Enter to accept the default value for a variable.

After rendering, `shortcut` initializes a git repository with an initial commit in the output directory.

## Template structure

```
my-template/
├── shortcut.json       # template metadata and variable definitions
└── template/
    ├── somefile.txt    # copied as-is
    └── go.mod.tmpl     # rendered with Go's text/template, .tmpl extension stripped
```

`shortcut.json` example:

```json
{
  "name": "my-template",
  "variables": [
    { "name": "ProjectName", "prompt": "Project name", "default": "my-project" },
    { "name": "GoModule",    "prompt": "Go module path", "default": "github.com/you/my-project" }
  ]
}
```

Files ending in `.tmpl` are rendered as Go templates. All other files are copied verbatim. Template syntax (`{{ .VarName }}`) works in both file contents and filenames.

## Install

```bash
go install github.com/rafamoreira/shortcut@latest
```

---

> Heavily inspired by [Cookiecutter](https://github.com/cookiecutter/cookiecutter) — a fantastic project that pioneered the template-based project scaffolding workflow. All credit to the Cookiecutter contributors for the idea.
