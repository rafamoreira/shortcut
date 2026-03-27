package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

func TestDjangoProjectTemplate(t *testing.T) {
	config, err := loadConfig("templates/django-project")
	if err != nil {
		t.Fatalf("django-project template config invalid: %v", err)
	}

	if config.Name != "django-project" {
		t.Errorf("got name %q, want %q", config.Name, "django-project")
	}

	if len(config.Variables) != 4 {
		t.Fatalf("expected 4 variables, got %d", len(config.Variables))
	}

	values := map[string]string{
		"ProjectName":       "test-project",
		"PackageName":       "test_project",
		"PythonVersion":     "3.13",
		"RuffTargetVersion": "py313",
	}

	outputDir := filepath.Join(t.TempDir(), "output")
	err = renderTemplate("templates/django-project", outputDir, values)
	if err != nil {
		t.Fatalf("failed to render django-project template: %v", err)
	}

	// Check pyproject.toml was rendered correctly
	data, err := os.ReadFile(filepath.Join(outputDir, "pyproject.toml"))
	if err != nil {
		t.Fatal("pyproject.toml not created")
	}
	got := string(data)
	if !strings.Contains(got, "test-project") {
		t.Errorf("pyproject.toml missing project name, got: %s", got)
	}
	if !strings.Contains(got, "django") {
		t.Errorf("pyproject.toml missing django dependency, got: %s", got)
	}
	if !strings.Contains(got, "[tool.mypy]") {
		t.Errorf("pyproject.toml missing mypy config, got: %s", got)
	}

	// Check manage.py exists and has correct project reference
	data, err = os.ReadFile(filepath.Join(outputDir, "manage.py"))
	if err != nil {
		t.Fatal("manage.py not created")
	}
	got = string(data)
	if !strings.Contains(got, "test_project.settings") {
		t.Errorf("manage.py missing settings reference, got: %s", got)
	}

	// Check Django project files
	data, err = os.ReadFile(filepath.Join(outputDir, "test_project", "settings.py"))
	if err != nil {
		t.Fatal("settings.py not created")
	}
	got = string(data)
	if !strings.Contains(got, "test_project") {
		t.Errorf("settings.py missing package name, got: %s", got)
	}

	data, err = os.ReadFile(filepath.Join(outputDir, "test_project", "urls.py"))
	if err != nil {
		t.Fatal("urls.py not created")
	}
	got = string(data)
	if !strings.Contains(got, "urlpatterns") {
		t.Errorf("urls.py missing urlpatterns, got: %s", got)
	}

	data, err = os.ReadFile(filepath.Join(outputDir, "test_project", "wsgi.py"))
	if err != nil {
		t.Fatal("wsgi.py not created")
	}
	got = string(data)
	if !strings.Contains(got, "test_project.settings") {
		t.Errorf("wsgi.py missing settings reference, got: %s", got)
	}

	data, err = os.ReadFile(filepath.Join(outputDir, "test_project", "asgi.py"))
	if err != nil {
		t.Fatal("asgi.py not created")
	}
	got = string(data)
	if !strings.Contains(got, "test_project.settings") {
		t.Errorf("asgi.py missing settings reference, got: %s", got)
	}

	// Check __init__.py exists
	data, err = os.ReadFile(filepath.Join(outputDir, "test_project", "__init__.py"))
	if err != nil {
		t.Fatal("test_project/__init__.py not created")
	}
	if len(data) != 0 {
		t.Errorf("__init__.py should be empty, got: %s", string(data))
	}

	// Check .gitignore
	data, err = os.ReadFile(filepath.Join(outputDir, ".gitignore"))
	if err != nil {
		t.Fatal(".gitignore not created")
	}
	got = string(data)
	if !strings.Contains(got, "__pycache__") {
		t.Errorf(".gitignore missing __pycache__, got: %s", got)
	}
	if !strings.Contains(got, "db.sqlite3") {
		t.Errorf(".gitignore missing db.sqlite3, got: %s", got)
	}
}
