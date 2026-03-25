package main

import (
	"bufio"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"time"
)

//go:embed licenses/*
var licensesFS embed.FS

type Variable struct {
	Name    string `json:"name"`
	Prompt  string `json:"prompt"`
	Default string `json:"default"`
}

type TemplateConfig struct {
	Name      string     `json:"name"`
	Variables []Variable `json:"variables"`
}

type LicenseTemplate struct {
	Key    string
	Name   string
	Target string
	Body   string
}

type SelectedLicense struct {
	Template LicenseTemplate
	Author   string
	Year     string
}

type PromptResult struct {
	Values  map[string]string
	License *SelectedLicense
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: shortcut <template-dir> [output-dir]\n")
		os.Exit(1)
	}

	templateDir := os.Args[1]
	var outputDir string
	if len(os.Args) >= 3 {
		outputDir = os.Args[2]
	}

	config, err := loadConfig(templateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading template config: %v\n", err)
		os.Exit(1)
	}

	result, err := promptVariables(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading input: %v\n", err)
		os.Exit(1)
	}

	if outputDir == "" {
		if projectName, ok := result.Values["ProjectName"]; ok {
			outputDir = projectName
		} else {
			outputDir = config.Name
		}
	}

	if err := renderTemplate(templateDir, outputDir, result.Values); err != nil {
		fmt.Fprintf(os.Stderr, "Error rendering template: %v\n", err)
		os.Exit(1)
	}

	if result.License != nil {
		if err := renderLicense(outputDir, *result.License); err != nil {
			fmt.Fprintf(os.Stderr, "Error rendering license: %v\n", err)
			os.Exit(1)
		}
	}

	if err := initGitRepo(outputDir); err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing git repo: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("\nProject created at: %s\n", outputDir)
}

func loadConfig(templateDir string) (*TemplateConfig, error) {
	configPath := filepath.Join(templateDir, "shortcut.json")
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", configPath, err)
	}

	var config TemplateConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	if config.Name == "" {
		return nil, fmt.Errorf("template name is required in %s", configPath)
	}
	for _, v := range config.Variables {
		if v.Name == "" {
			return nil, fmt.Errorf("variable name is required in %s", configPath)
		}
	}

	return &config, nil
}

func promptVariables(config *TemplateConfig) (*PromptResult, error) {
	licensesSub, err := fs.Sub(licensesFS, "licenses")
	if err != nil {
		return nil, fmt.Errorf("accessing embedded licenses: %w", err)
	}

	licenses, err := loadLicenseTemplates(licensesSub)
	if err != nil {
		return nil, err
	}

	return promptVariablesFrom(config, licenses, os.Stdin, os.Stdout, time.Now())
}

func promptVariablesFrom(config *TemplateConfig, licenses []LicenseTemplate, in io.Reader, out io.Writer, now time.Time) (*PromptResult, error) {
	values := make(map[string]string)
	reader := bufio.NewReader(in)
	result := &PromptResult{Values: values}

	fmt.Fprintf(out, "Setting up project from template: %s\n\n", config.Name)

	for _, v := range config.Variables {
		prompt := v.Prompt
		if prompt == "" {
			prompt = v.Name
		}

		for {
			if v.Default != "" {
				fmt.Fprintf(out, "%s [%s]: ", prompt, v.Default)
			} else {
				fmt.Fprintf(out, "%s: ", prompt)
			}

			input, err := reader.ReadString('\n')
			if err != nil {
				return nil, err
			}

			input = strings.TrimSpace(input)
			if input == "" {
				input = v.Default
			}

			if input != "" {
				values[v.Name] = input
				break
			}

			fmt.Fprintf(out, "%s cannot be empty\n", prompt)
		}
	}

	if len(licenses) > 0 {
		selected, err := promptLicenseSelection(reader, out, licenses)
		if err != nil {
			return nil, err
		}
		if selected != nil {
			author, err := promptNonEmptyValue(reader, out, "License author name")
			if err != nil {
				return nil, err
			}
			result.License = &SelectedLicense{
				Template: *selected,
				Author:   author,
				Year:     strconv.Itoa(now.Year()),
			}
		}
	}

	return result, nil
}

func loadLicenseTemplates(fsys fs.FS) ([]LicenseTemplate, error) {
	var licenses []LicenseTemplate

	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(d.Name()) != ".tmpl" {
			return nil
		}

		body, err := fs.ReadFile(fsys, path)
		if err != nil {
			return fmt.Errorf("reading license template %s: %w", d.Name(), err)
		}

		key := strings.TrimSuffix(d.Name(), ".tmpl")
		licenses = append(licenses, LicenseTemplate{
			Key:    key,
			Name:   strings.ToUpper(key),
			Target: "LICENSE",
			Body:   string(body),
		})

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading licenses: %w", err)
	}

	sort.Slice(licenses, func(i, j int) bool {
		return licenses[i].Name < licenses[j].Name
	})

	return licenses, nil
}

func promptLicenseSelection(reader *bufio.Reader, out io.Writer, licenses []LicenseTemplate) (*LicenseTemplate, error) {
	fmt.Fprintln(out, "Include license file?")
	fmt.Fprintln(out, "1) No")
	for i, license := range licenses {
		fmt.Fprintf(out, "%d) %s\n", i+2, license.Name)
	}
	fmt.Fprint(out, "Select option [1]: ")

	input, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}

	input = strings.TrimSpace(input)
	if input == "" {
		input = "1"
	}

	choice, err := strconv.Atoi(input)
	if err != nil {
		return nil, fmt.Errorf("invalid license selection %q", input)
	}
	if choice == 1 {
		return nil, nil
	}

	index := choice - 2
	if index < 0 || index >= len(licenses) {
		return nil, fmt.Errorf("invalid license selection %q", input)
	}

	return &licenses[index], nil
}

func promptNonEmptyValue(reader *bufio.Reader, out io.Writer, prompt string) (string, error) {
	for {
		fmt.Fprintf(out, "%s: ", prompt)
		input, err := reader.ReadString('\n')
		if err != nil {
			return "", err
		}

		input = strings.TrimSpace(input)
		if input != "" {
			return input, nil
		}

		fmt.Fprintf(out, "%s cannot be empty\n", prompt)
	}
}

func renderTemplate(templateDir, outputDir string, values map[string]string) error {
	contentDir := filepath.Join(templateDir, "template")

	info, err := os.Stat(contentDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("template directory %s does not exist", contentDir)
	}

	if entries, err := os.ReadDir(outputDir); err == nil && len(entries) > 0 {
		return fmt.Errorf("output directory %s already exists and is not empty", outputDir)
	}

	return filepath.WalkDir(contentDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(contentDir, path)
		if err != nil {
			return err
		}

		// Process the path itself as a template (supports {{.Var}} in filenames/dirs)
		processedPath, err := renderString(relPath, values)
		if err != nil {
			return fmt.Errorf("processing path %s: %w", relPath, err)
		}

		// Files with a .tmpl extension are treated as templates: content is rendered
		// and the .tmpl suffix is stripped from the output path. All other files are
		// copied verbatim.
		isTemplate := filepath.Ext(processedPath) == ".tmpl"
		if isTemplate {
			processedPath = strings.TrimSuffix(processedPath, ".tmpl")
		}

		destPath := filepath.Join(outputDir, processedPath)

		if d.IsDir() {
			return os.MkdirAll(destPath, 0o755)
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading %s: %w", path, err)
		}

		var outputContent []byte
		if isTemplate {
			rendered, err := renderString(string(content), values)
			if err != nil {
				return fmt.Errorf("rendering %s: %w", relPath, err)
			}
			outputContent = []byte(rendered)
		} else {
			outputContent = content
		}

		// Preserve the source file's permissions
		sourceInfo, err := d.Info()
		if err != nil {
			return err
		}

		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			return err
		}

		return os.WriteFile(destPath, outputContent, sourceInfo.Mode())
	})
}

func renderLicense(outputDir string, license SelectedLicense) error {
	content, err := renderString(license.Template.Body, map[string]string{
		"LicenseAuthor": license.Author,
		"LicenseYear":   license.Year,
	})
	if err != nil {
		return fmt.Errorf("rendering %s license: %w", license.Template.Name, err)
	}

	destPath := filepath.Join(outputDir, license.Template.Target)
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}

	return os.WriteFile(destPath, []byte(content), 0o644)
}

func renderString(text string, values map[string]string) (string, error) {
	tmpl, err := template.New("").Option("missingkey=error").Parse(text)
	if err != nil {
		return "", err
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, values); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func initGitRepo(dir string) error {
	cmds := []struct {
		name string
		args []string
	}{
		{"git", []string{"init"}},
		{"git", []string{"add", "-A"}},
		{"git", []string{"-c", "commit.gpgsign=false", "commit", "-m", "Initial"}},
	}

	for _, c := range cmds {
		cmd := exec.Command(c.name, c.args...)
		cmd.Dir = dir
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("running %s %v: %w", c.name, c.args, err)
		}
	}

	return nil
}
