package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestLoadConfig(t *testing.T) {
	t.Run("valid config", func(t *testing.T) {
		dir := t.TempDir()
		config := TemplateConfig{
			Name: "test-template",
			Variables: []Variable{
				{Name: "Foo", Prompt: "Enter foo", Default: "bar"},
				{Name: "Baz", Prompt: "Enter baz"},
			},
		}
		data, _ := json.Marshal(config)
		os.WriteFile(filepath.Join(dir, "shortcut.json"), data, 0o644)

		got, err := loadConfig(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Name != "test-template" {
			t.Errorf("got name %q, want %q", got.Name, "test-template")
		}
		if len(got.Variables) != 2 {
			t.Fatalf("got %d variables, want 2", len(got.Variables))
		}
		if got.Variables[0].Name != "Foo" {
			t.Errorf("got variable name %q, want %q", got.Variables[0].Name, "Foo")
		}
		if got.Variables[0].Default != "bar" {
			t.Errorf("got default %q, want %q", got.Variables[0].Default, "bar")
		}
	})

	t.Run("missing config file", func(t *testing.T) {
		dir := t.TempDir()
		_, err := loadConfig(dir)
		if err == nil {
			t.Fatal("expected error for missing config")
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "shortcut.json"), []byte("{invalid"), 0o644)
		_, err := loadConfig(dir)
		if err == nil {
			t.Fatal("expected error for invalid JSON")
		}
	})

	t.Run("rejects empty template name", func(t *testing.T) {
		dir := t.TempDir()
		config := TemplateConfig{
			Name:      "",
			Variables: []Variable{{Name: "Foo", Prompt: "Enter foo"}},
		}
		data, _ := json.Marshal(config)
		os.WriteFile(filepath.Join(dir, "shortcut.json"), data, 0o644)

		_, err := loadConfig(dir)
		if err == nil {
			t.Fatal("expected error for empty template name")
		}
	})

	t.Run("rejects variable with empty name", func(t *testing.T) {
		dir := t.TempDir()
		config := TemplateConfig{
			Name:      "test",
			Variables: []Variable{{Name: "", Prompt: "Enter something"}},
		}
		data, _ := json.Marshal(config)
		os.WriteFile(filepath.Join(dir, "shortcut.json"), data, 0o644)

		_, err := loadConfig(dir)
		if err == nil {
			t.Fatal("expected error for empty variable name")
		}
	})
}

func TestLoadLicenseTemplates(t *testing.T) {
	t.Run("loads licenses from fs.FS", func(t *testing.T) {
		fsys := fstest.MapFS{
			"mit.tmpl": &fstest.MapFile{Data: []byte("MIT License\n")},
		}

		got, err := loadLicenseTemplates(fsys)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("got %d licenses, want 1", len(got))
		}
		if got[0].Key != "mit" {
			t.Errorf("got key %q, want %q", got[0].Key, "mit")
		}
		if got[0].Name != "MIT" {
			t.Errorf("got name %q, want %q", got[0].Name, "MIT")
		}
		if got[0].Target != "LICENSE" {
			t.Errorf("got target %q, want %q", got[0].Target, "LICENSE")
		}
		if got[0].Body != "MIT License\n" {
			t.Errorf("got body %q, want %q", got[0].Body, "MIT License\n")
		}
	})

	t.Run("skips non-tmpl files", func(t *testing.T) {
		fsys := fstest.MapFS{
			"mit.tmpl":  &fstest.MapFile{Data: []byte("MIT License\n")},
			"README.md": &fstest.MapFile{Data: []byte("not a license")},
		}

		got, err := loadLicenseTemplates(fsys)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("got %d licenses, want 1", len(got))
		}
	})

	t.Run("returns empty slice for empty fs", func(t *testing.T) {
		fsys := fstest.MapFS{}

		got, err := loadLicenseTemplates(fsys)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("got %d licenses, want 0", len(got))
		}
	})

	t.Run("bundled licenses are embedded and valid", func(t *testing.T) {
		sub, err := fs.Sub(licensesFS, "licenses")
		if err != nil {
			t.Fatalf("unexpected error getting sub fs: %v", err)
		}
		got, err := loadLicenseTemplates(sub)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) == 0 {
			t.Fatal("expected at least one bundled license")
		}
		if got[0].Target != "LICENSE" {
			t.Errorf("got target %q, want %q", got[0].Target, "LICENSE")
		}
	})
}

func TestPromptVariables(t *testing.T) {
	t.Run("user provides values", func(t *testing.T) {
		config := &TemplateConfig{
			Name: "test",
			Variables: []Variable{
				{Name: "Name", Prompt: "Your name", Default: "default-name"},
				{Name: "Version", Prompt: "Version"},
			},
		}

		in, cleanup := tempFileWithContent(t, "alice\n1.0\n")
		defer cleanup()

		out, err := os.CreateTemp("", "out")
		if err != nil {
			t.Fatal(err)
		}
		defer os.Remove(out.Name())
		defer out.Close()

		values, err := promptVariablesFrom(config, nil, in, out, time.Date(2026, time.March, 25, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if values.Values["Name"] != "alice" {
			t.Errorf("got Name=%q, want %q", values.Values["Name"], "alice")
		}
		if values.Values["Version"] != "1.0" {
			t.Errorf("got Version=%q, want %q", values.Values["Version"], "1.0")
		}
	})

	t.Run("user accepts defaults", func(t *testing.T) {
		config := &TemplateConfig{
			Name: "test",
			Variables: []Variable{
				{Name: "Name", Prompt: "Your name", Default: "default-name"},
				{Name: "Lang", Prompt: "Language", Default: "go"},
			},
		}

		in, cleanup := tempFileWithContent(t, "\n\n")
		defer cleanup()

		out, err := os.CreateTemp("", "out")
		if err != nil {
			t.Fatal(err)
		}
		defer os.Remove(out.Name())
		defer out.Close()

		values, err := promptVariablesFrom(config, nil, in, out, time.Date(2026, time.March, 25, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if values.Values["Name"] != "default-name" {
			t.Errorf("got Name=%q, want %q", values.Values["Name"], "default-name")
		}
		if values.Values["Lang"] != "go" {
			t.Errorf("got Lang=%q, want %q", values.Values["Lang"], "go")
		}
	})

	t.Run("falls back to variable name when no prompt", func(t *testing.T) {
		config := &TemplateConfig{
			Name: "test",
			Variables: []Variable{
				{Name: "MyVar"},
			},
		}

		in, cleanup := tempFileWithContent(t, "hello\n")
		defer cleanup()

		out, err := os.CreateTemp("", "out")
		if err != nil {
			t.Fatal(err)
		}
		defer os.Remove(out.Name())
		defer out.Close()

		values, err := promptVariablesFrom(config, nil, in, out, time.Date(2026, time.March, 25, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if values.Values["MyVar"] != "hello" {
			t.Errorf("got MyVar=%q, want %q", values.Values["MyVar"], "hello")
		}

		// Verify the prompt output used the variable name
		out.Seek(0, 0)
		buf := make([]byte, 1024)
		n, _ := out.Read(buf)
		output := string(buf[:n])
		if !strings.Contains(output, "MyVar:") {
			t.Errorf("expected prompt to contain 'MyVar:', got %q", output)
		}
	})

	t.Run("re-prompts when required variable is empty", func(t *testing.T) {
		config := &TemplateConfig{
			Name: "test",
			Variables: []Variable{
				{Name: "ProjectName", Prompt: "Project name"},
			},
		}

		// First input is empty, second provides a value
		var in bytes.Buffer
		in.WriteString("\nmy-app\n")

		var out bytes.Buffer
		values, err := promptVariablesFrom(config, nil, &in, &out, time.Date(2026, time.March, 25, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if values.Values["ProjectName"] != "my-app" {
			t.Errorf("got ProjectName=%q, want %q", values.Values["ProjectName"], "my-app")
		}

		output := out.String()
		if !strings.Contains(output, "Project name cannot be empty") {
			t.Errorf("expected validation message, got %q", output)
		}
	})

	t.Run("includes license selection and author prompt", func(t *testing.T) {
		config := &TemplateConfig{
			Name: "test",
			Variables: []Variable{
				{Name: "ProjectName", Prompt: "Project name"},
			},
		}

		licenses := []LicenseTemplate{
			{
				Key:    "mit",
				Name:   "MIT",
				Target: "LICENSE",
				Body:   "Copyright (c) {{.LicenseYear}} {{.LicenseAuthor}}\n",
			},
		}

		var in bytes.Buffer
		in.WriteString("my-app\n2\nJane Doe\n")

		var out bytes.Buffer
		values, err := promptVariablesFrom(config, licenses, &in, &out, time.Date(2026, time.March, 25, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if values.Values["ProjectName"] != "my-app" {
			t.Errorf("got ProjectName=%q, want %q", values.Values["ProjectName"], "my-app")
		}
		if values.License == nil {
			t.Fatal("expected selected license")
		}
		if values.License.Template.Name != "MIT" {
			t.Errorf("got License=%q, want %q", values.License.Template.Name, "MIT")
		}
		if values.License.Author != "Jane Doe" {
			t.Errorf("got LicenseAuthor=%q, want %q", values.License.Author, "Jane Doe")
		}
		if values.License.Year != "2026" {
			t.Errorf("got LicenseYear=%q, want %q", values.License.Year, "2026")
		}

		output := out.String()
		if !strings.Contains(output, "Include license file?") {
			t.Errorf("expected license selection prompt, got %q", output)
		}
		if !strings.Contains(output, "1) No") {
			t.Errorf("expected first option to be no, got %q", output)
		}
		if !strings.Contains(output, "2) MIT") {
			t.Errorf("expected MIT option, got %q", output)
		}
		if !strings.Contains(output, "License author name") {
			t.Errorf("expected author prompt, got %q", output)
		}
	})

	t.Run("rejects invalid license selection", func(t *testing.T) {
		config := &TemplateConfig{Name: "test"}
		licenses := []LicenseTemplate{{Key: "mit", Name: "MIT", Target: "LICENSE", Body: "body"}}

		var in bytes.Buffer
		in.WriteString("9\n")

		var out bytes.Buffer
		_, err := promptVariablesFrom(config, licenses, &in, &out, time.Date(2026, time.March, 25, 0, 0, 0, 0, time.UTC))
		if err == nil {
			t.Fatal("expected invalid selection error")
		}
	})

	t.Run("requires non-empty license author", func(t *testing.T) {
		config := &TemplateConfig{Name: "test"}
		licenses := []LicenseTemplate{{Key: "mit", Name: "MIT", Target: "LICENSE", Body: "body"}}

		var in bytes.Buffer
		in.WriteString("2\n\nJane Doe\n")

		var out bytes.Buffer
		values, err := promptVariablesFrom(config, licenses, &in, &out, time.Date(2026, time.March, 25, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if values.License == nil {
			t.Fatal("expected selected license")
		}
		if values.License.Author != "Jane Doe" {
			t.Errorf("got LicenseAuthor=%q, want %q", values.License.Author, "Jane Doe")
		}
		if !strings.Contains(out.String(), "License author name cannot be empty") {
			t.Errorf("expected validation message, got %q", out.String())
		}
	})
}

func TestRenderString(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		values map[string]string
		want   string
		err    bool
	}{
		{
			name:   "simple substitution",
			text:   "Hello, {{.Name}}!",
			values: map[string]string{"Name": "World"},
			want:   "Hello, World!",
		},
		{
			name:   "multiple variables",
			text:   "module {{.Module}}\n\ngo {{.Version}}\n",
			values: map[string]string{"Module": "example.com/foo", "Version": "1.21"},
			want:   "module example.com/foo\n\ngo 1.21\n",
		},
		{
			name:   "no variables",
			text:   "plain text",
			values: map[string]string{},
			want:   "plain text",
		},
		{
			name:   "invalid template syntax",
			text:   "{{.Oops",
			values: map[string]string{},
			err:    true,
		},
		{
			name:   "missing variable",
			text:   "{{.Missing}}",
			values: map[string]string{},
			err:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := renderString(tt.text, tt.values)
			if tt.err {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderTemplate(t *testing.T) {
	t.Run("renders files and directories", func(t *testing.T) {
		templateDir := t.TempDir()
		contentDir := filepath.Join(templateDir, "template")
		os.MkdirAll(filepath.Join(contentDir, "cmd"), 0o755)

		os.WriteFile(filepath.Join(contentDir, "go.mod.tmpl"), []byte("module {{.Module}}\n\ngo {{.Version}}\n"), 0o644)
		os.WriteFile(filepath.Join(contentDir, "cmd", "main.go.tmpl"), []byte("package main\n\n// {{.Name}} entry point\n"), 0o644)

		outputDir := filepath.Join(t.TempDir(), "output")
		values := map[string]string{
			"Module":  "github.com/test/app",
			"Version": "1.22",
			"Name":    "myapp",
		}

		err := renderTemplate(templateDir, outputDir, values)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Check go.mod
		data, err := os.ReadFile(filepath.Join(outputDir, "go.mod"))
		if err != nil {
			t.Fatalf("go.mod not created: %v", err)
		}
		want := "module github.com/test/app\n\ngo 1.22\n"
		if string(data) != want {
			t.Errorf("go.mod content:\ngot:  %q\nwant: %q", string(data), want)
		}

		// Check nested file
		data, err = os.ReadFile(filepath.Join(outputDir, "cmd", "main.go"))
		if err != nil {
			t.Fatalf("cmd/main.go not created: %v", err)
		}
		want = "package main\n\n// myapp entry point\n"
		if string(data) != want {
			t.Errorf("cmd/main.go content:\ngot:  %q\nwant: %q", string(data), want)
		}
	})

	t.Run("renders template variables in filenames", func(t *testing.T) {
		templateDir := t.TempDir()
		contentDir := filepath.Join(templateDir, "template")
		os.MkdirAll(contentDir, 0o755)

		os.WriteFile(filepath.Join(contentDir, "{{.Name}}.txt.tmpl"), []byte("content for {{.Name}}"), 0o644)

		outputDir := filepath.Join(t.TempDir(), "output")
		values := map[string]string{"Name": "hello"}

		err := renderTemplate(templateDir, outputDir, values)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		data, err := os.ReadFile(filepath.Join(outputDir, "hello.txt"))
		if err != nil {
			t.Fatalf("hello.txt not created: %v", err)
		}
		if string(data) != "content for hello" {
			t.Errorf("got %q, want %q", string(data), "content for hello")
		}
	})

	t.Run("preserves file permissions", func(t *testing.T) {
		templateDir := t.TempDir()
		contentDir := filepath.Join(templateDir, "template")
		os.MkdirAll(contentDir, 0o755)

		scriptPath := filepath.Join(contentDir, "run.sh.tmpl")
		os.WriteFile(scriptPath, []byte("#!/bin/sh\necho {{.Name}}"), 0o755)

		outputDir := filepath.Join(t.TempDir(), "output")
		values := map[string]string{"Name": "test"}

		err := renderTemplate(templateDir, outputDir, values)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		info, err := os.Stat(filepath.Join(outputDir, "run.sh"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Errorf("expected executable permission, got %v", info.Mode().Perm())
		}
	})

	t.Run("missing template directory", func(t *testing.T) {
		err := renderTemplate("/nonexistent", "/tmp/out", map[string]string{})
		if err == nil {
			t.Fatal("expected error for missing template dir")
		}
	})

	t.Run("errors when output directory already exists and is non-empty", func(t *testing.T) {
		templateDir := t.TempDir()
		contentDir := filepath.Join(templateDir, "template")
		os.MkdirAll(contentDir, 0o755)
		os.WriteFile(filepath.Join(contentDir, "file.txt"), []byte("hello"), 0o644)

		outputDir := t.TempDir()
		os.WriteFile(filepath.Join(outputDir, "existing.txt"), []byte("data"), 0o644)

		err := renderTemplate(templateDir, outputDir, map[string]string{})
		if err == nil {
			t.Fatal("expected error for non-empty output directory")
		}
		if !strings.Contains(err.Error(), "already exists and is not empty") {
			t.Errorf("unexpected error message: %v", err)
		}
	})

	t.Run("allows writing to an empty existing directory", func(t *testing.T) {
		templateDir := t.TempDir()
		contentDir := filepath.Join(templateDir, "template")
		os.MkdirAll(contentDir, 0o755)
		os.WriteFile(filepath.Join(contentDir, "file.txt"), []byte("hello"), 0o644)

		outputDir := t.TempDir() // exists but empty

		err := renderTemplate(templateDir, outputDir, map[string]string{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("static files are copied verbatim", func(t *testing.T) {
		templateDir := t.TempDir()
		contentDir := filepath.Join(templateDir, "template")
		os.MkdirAll(contentDir, 0o755)

		// File without .tmpl extension: content should NOT be rendered
		os.WriteFile(filepath.Join(contentDir, "raw.txt"), []byte("hello {{.Name}} world"), 0o644)

		outputDir := filepath.Join(t.TempDir(), "output")
		values := map[string]string{"Name": "replaced"}

		err := renderTemplate(templateDir, outputDir, values)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		data, err := os.ReadFile(filepath.Join(outputDir, "raw.txt"))
		if err != nil {
			t.Fatalf("raw.txt not created: %v", err)
		}
		want := "hello {{.Name}} world"
		if string(data) != want {
			t.Errorf("static file content was modified:\ngot:  %q\nwant: %q", string(data), want)
		}
	})

	t.Run("tmpl files have content rendered and extension stripped", func(t *testing.T) {
		templateDir := t.TempDir()
		contentDir := filepath.Join(templateDir, "template")
		os.MkdirAll(contentDir, 0o755)

		// File with .tmpl extension: content should be rendered, .tmpl stripped from output name
		os.WriteFile(filepath.Join(contentDir, "config.yaml.tmpl"), []byte("name: {{.Name}}\nversion: {{.Version}}"), 0o644)

		outputDir := filepath.Join(t.TempDir(), "output")
		values := map[string]string{"Name": "myapp", "Version": "2.0"}

		err := renderTemplate(templateDir, outputDir, values)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Output file should be config.yaml (not config.yaml.tmpl)
		data, err := os.ReadFile(filepath.Join(outputDir, "config.yaml"))
		if err != nil {
			t.Fatalf("config.yaml not created: %v", err)
		}
		want := "name: myapp\nversion: 2.0"
		if string(data) != want {
			t.Errorf("rendered content:\ngot:  %q\nwant: %q", string(data), want)
		}

		// Original .tmpl file should not exist in output
		if _, err := os.Stat(filepath.Join(outputDir, "config.yaml.tmpl")); err == nil {
			t.Error("config.yaml.tmpl should not exist in output directory")
		}
	})

	t.Run("handles dotfiles", func(t *testing.T) {
		templateDir := t.TempDir()
		contentDir := filepath.Join(templateDir, "template")
		os.MkdirAll(contentDir, 0o755)

		os.WriteFile(filepath.Join(contentDir, ".gitignore.tmpl"), []byte("{{.Name}}\n*.out\n"), 0o644)

		outputDir := filepath.Join(t.TempDir(), "output")
		values := map[string]string{"Name": "mybin"}

		err := renderTemplate(templateDir, outputDir, values)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		data, err := os.ReadFile(filepath.Join(outputDir, ".gitignore"))
		if err != nil {
			t.Fatalf(".gitignore not created: %v", err)
		}
		if string(data) != "mybin\n*.out\n" {
			t.Errorf("got %q, want %q", string(data), "mybin\n*.out\n")
		}
	})
}

func TestRenderLicense(t *testing.T) {
	t.Run("creates selected license file", func(t *testing.T) {
		outputDir := t.TempDir()
		license := SelectedLicense{
			Template: LicenseTemplate{
				Key:    "mit",
				Name:   "MIT",
				Target: "LICENSE",
				Body: "MIT License\n\n" +
					"Copyright (c) {{.LicenseYear}} {{.LicenseAuthor}}\n",
			},
			Author: "Jane Doe",
			Year:   "2026",
		}

		if err := renderLicense(outputDir, license); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		data, err := os.ReadFile(filepath.Join(outputDir, "LICENSE"))
		if err != nil {
			t.Fatalf("LICENSE not created: %v", err)
		}

		want := "MIT License\n\nCopyright (c) 2026 Jane Doe\n"
		if string(data) != want {
			t.Errorf("got %q, want %q", string(data), want)
		}
	})
}

func TestInitGitRepo(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "file.txt"), []byte("hello"), 0o644)

	err := initGitRepo(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify .git directory exists
	info, err := os.Stat(filepath.Join(dir, ".git"))
	if err != nil {
		t.Fatal("expected .git directory")
	}
	if !info.IsDir() {
		t.Fatal(".git should be a directory")
	}
}

func TestReferenceTemplate(t *testing.T) {
	// Verify the bundled go-project template is valid
	config, err := loadConfig("templates/go-project")
	if err != nil {
		t.Fatalf("reference template config invalid: %v", err)
	}

	if config.Name != "go-project" {
		t.Errorf("got name %q, want %q", config.Name, "go-project")
	}

	if len(config.Variables) != 3 {
		t.Fatalf("expected 3 variables, got %d", len(config.Variables))
	}

	// Verify all template files can be parsed
	values := map[string]string{
		"ProjectName": "test-project",
		"GoModule":    "github.com/test/project",
		"GoVersion":   "1.24",
	}

	outputDir := filepath.Join(t.TempDir(), "output")
	err = renderTemplate("templates/go-project", outputDir, values)
	if err != nil {
		t.Fatalf("failed to render reference template: %v", err)
	}

	// Check go.mod was rendered correctly
	data, err := os.ReadFile(filepath.Join(outputDir, "go.mod"))
	if err != nil {
		t.Fatal("go.mod not created")
	}
	got := string(data)
	if !strings.Contains(got, "github.com/test/project") {
		t.Errorf("go.mod missing module path, got: %s", got)
	}
	if !strings.Contains(got, "go 1.24") {
		t.Errorf("go.mod missing go version, got: %s", got)
	}

	// Check .gitignore was rendered correctly
	data, err = os.ReadFile(filepath.Join(outputDir, ".gitignore"))
	if err != nil {
		t.Fatal(".gitignore not created")
	}
	got = string(data)
	if !strings.Contains(got, "test-project") {
		t.Errorf(".gitignore missing project name, got: %s", got)
	}
}

// helpers

func tempFileWithContent(t *testing.T, content string) (*os.File, func()) {
	t.Helper()
	f, err := os.CreateTemp("", "test-input")
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(content)
	f.Seek(0, 0)
	return f, func() {
		f.Close()
		os.Remove(f.Name())
	}
}

