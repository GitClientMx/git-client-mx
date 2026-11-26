package services

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// De sjablonen waarmee een nieuwe repository begint (H15): een .gitignore en een licentie. Ze zitten in
// de app, zodat er geen netwerk voor nodig is. De licenties zijn de officiële teksten; de .gitignore-
// sjablonen zijn voor deze app geschreven en vallen onder dezelfde licentie als de app.

//go:embed starter/gitignore/*.gitignore starter/licenses/*.txt
var starterFiles embed.FS

// StarterTemplate is een sjabloon dat de gebruiker kan kiezen.
type StarterTemplate struct {
	// ID is wat de gebruiker kiest en wat InitWith terugvraagt; Name staat in de lijst.
	ID   string `json:"id"`
	Name string `json:"name"`
}

// StarterTemplates zijn de keuzelijsten van de dialoog New repository.
type StarterTemplates struct {
	Gitignores []StarterTemplate `json:"gitignores"`
	Licenses   []StarterTemplate `json:"licenses"`
	// Holder is het voorstel voor de naam bij de licentie: user.name uit de globale git-config, of leeg.
	Holder string `json:"holder"`
}

// StarterFiles is wat de gebruiker koos. Leeg is "geen".
type StarterFiles struct {
	Gitignore string `json:"gitignore"`
	License   string `json:"license"`
	// Holder en Year komen in de tekst van een licentie die ze nodig heeft (MIT).
	Holder string `json:"holder"`
	Year   int    `json:"year"`
}

var starterGitignores = []StarterTemplate{
	{ID: "Go", Name: "Go"},
	{ID: "Node", Name: "Node"},
	{ID: "Python", Name: "Python"},
	{ID: "PHP", Name: "PHP"},
	{ID: "DotNet", Name: ".NET"},
	{ID: "Java", Name: "Java"},
	{ID: "VisualStudio", Name: "Visual Studio"},
}

var starterLicenses = []StarterTemplate{
	{ID: "MIT", Name: "MIT"},
	{ID: "Apache-2.0", Name: "Apache 2.0"},
	{ID: "GPL-3.0", Name: "GPL 3.0"},
	{ID: "MPL-2.0", Name: "MPL 2.0"},
}

// StarterTemplates geeft de sjablonen en het voorstel voor de naam bij de licentie.
func (s *CloneService) StarterTemplates(ctx context.Context) (StarterTemplates, error) {
	holder, err := s.git.GlobalConfig(ctx, "user.name")
	if err != nil {
		holder = ""
	}

	return StarterTemplates{Gitignores: starterGitignores, Licenses: starterLicenses, Holder: strings.TrimSpace(holder)}, nil
}

// starterText geeft de tekst van een gekozen sjabloon, of "" bij een lege keuze. Een onbekend id is
// een fout: de keuze komt van buiten en wordt niet als pad gebruikt.
func starterText(kind string, list []StarterTemplate, id, pattern string) (string, error) {
	if id == "" {
		return "", nil
	}
	for _, template := range list {
		if template.ID != id {
			continue
		}
		data, err := starterFiles.ReadFile(fmt.Sprintf(pattern, template.ID))
		if err != nil {
			return "", err
		}

		return string(data), nil
	}

	return "", invalidArgument("unknown " + kind + " template")
}

// starterOutput zijn de bestanden die bij een init gemaakt worden: bestandsnaam en inhoud.
func starterOutput(files StarterFiles) (map[string]string, error) {
	out := map[string]string{}

	text, err := starterText("gitignore", starterGitignores, files.Gitignore, "starter/gitignore/%s.gitignore")
	if err != nil {
		return nil, err
	}
	if text != "" {
		out[".gitignore"] = text
	}

	text, err = starterText("license", starterLicenses, files.License, "starter/licenses/%s.txt")
	if err != nil {
		return nil, err
	}
	if text != "" {
		holder := strings.TrimSpace(files.Holder)
		if strings.Contains(text, "{{holder}}") && (holder == "" || strings.ContainsAny(holder, "\r\n\x00")) {
			return nil, invalidArgument("the license needs the name of its holder, on one line")
		}
		if strings.Contains(text, "{{year}}") && (files.Year < 1900 || files.Year > 9999) {
			return nil, invalidArgument("the license needs a year")
		}
		out["LICENSE"] = strings.NewReplacer("{{holder}}", holder, "{{year}}", fmt.Sprint(files.Year)).Replace(text)
	}

	return out, nil
}

// writeStarterFiles zet de bestanden in dest. Een bestand dat er al staat, blijft zoals het is: de app
// overschrijft niets van de gebruiker. Het geeft de namen die het niet schreef.
func writeStarterFiles(dest string, output map[string]string) (skipped []string, err error) {
	for name, content := range output {
		file, openErr := os.OpenFile(filepath.Join(dest, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // Een bestand in de repository, geen geheim.
		if errors.Is(openErr, fs.ErrExist) {
			skipped = append(skipped, name)

			continue
		}
		if openErr != nil {
			return skipped, openErr
		}
		_, writeErr := file.WriteString(content)
		if closeErr := file.Close(); writeErr == nil {
			writeErr = closeErr
		}
		if writeErr != nil {
			return skipped, writeErr
		}
	}

	return skipped, nil
}
