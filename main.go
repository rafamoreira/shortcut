package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"
)

type Variable struct {
	Name    string `json:"name"`
	Prompt  string `json:"prompt"`
	Default string `json:"default"`
}

type TemplateConfig struct {
	Name      string     `json:"name"`
	Variables []Variable `json:"variables"`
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

	values, err := promptVariables(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading input: %v\n", err)
		os.Exit(1)
	}

	if outputDir == "" {
		if projectName, ok := values["ProjectName"]; ok {
			outputDir = projectName
		} else {
			outputDir = config.Name
		}
	}

	if err := renderTemplate(templateDir, outputDir, values); err != nil {
		fmt.Fprintf(os.Stderr, "Error rendering template: %v\n", err)
		os.Exit(1)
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

	return &config, nil
}

func promptVariables(config *TemplateConfig) (map[string]string, error) {
	return promptVariablesFrom(config, os.Stdin, os.Stdout)
}

func promptVariablesFrom(config *TemplateConfig, in *os.File, out *os.File) (map[string]string, error) {
	values := make(map[string]string)
	reader := bufio.NewReader(in)

	fmt.Fprintf(out, "Setting up project from template: %s\n\n", config.Name)

	for _, v := range config.Variables {
		prompt := v.Prompt
		if prompt == "" {
			prompt = v.Name
		}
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

		values[v.Name] = input
	}

	return values, nil
}

func renderTemplate(templateDir, outputDir string, values map[string]string) error {
	contentDir := filepath.Join(templateDir, "template")

	info, err := os.Stat(contentDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("template directory %s does not exist", contentDir)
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
		{"git", []string{"-c", "commit.gpgsign=false", "commit", "-m", "initial"}},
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
