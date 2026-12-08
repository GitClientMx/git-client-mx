package services

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// De compose-projectnaam van een worktree (107). Docker compose noemt een project naar zijn map;
// twee worktrees met dezelfde mapnaam delen dan containers en volumes. Daarom krijgt een commando in
// een worktree COMPOSE_PROJECT_NAME mee, tenzij de gebruiker zelf al een naam koos.

const (
	// projectPlaceholder in de commando's en het adres wordt de projectnaam van de worktree.
	projectPlaceholder = "{project}"
	composeVariable    = "COMPOSE_PROJECT_NAME"
	// maxProjectSlug is hoeveel tekens van de mapnaam in de projectnaam komen.
	maxProjectSlug = 30
	// maxComposeBytes is hoeveel van een compose- of .env-bestand er gelezen wordt.
	maxComposeBytes = 1 << 20
)

var (
	// composeName vindt een naam op het hoogste niveau van een compose-bestand.
	composeName = regexp.MustCompile(`(?m)^(name|"name"|'name')[ \t]*:[ \t]*[^ \t\r\n#]`)
	// dotEnvProject en dotEnvFiles vinden de variabelen van compose in een .env-bestand.
	dotEnvProject = regexp.MustCompile(`(?m)^[ \t]*(export[ \t]+)?` + composeVariable + `[ \t]*=[ \t]*["']?[^ \t\r\n"'#]`)
	dotEnvFiles   = regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?COMPOSE_FILE[ \t]*=[ \t]*["']?([^\r\n"'#]+)`)
)

// composeProject is de naam van de worktree op path: kleine letters, cijfers, - en _, beginnend met een
// letter of cijfer. De mapnaam is voor de lezer; de hash van het hele pad houdt worktrees met
// gelijkende namen of uit andere repositories uit elkaar, en blijft hetzelfde voor dezelfde map.
func composeProject(path string) string {
	slug := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}

		return '-'
	}, strings.ToLower(filepath.Base(path)))
	slug = strings.TrimLeft(slug, "-_")
	slug = strings.TrimRight(slug[:min(len(slug), maxProjectSlug)], "-_")
	if slug == "" {
		slug = "worktree"
	}
	sum := sha256.Sum256([]byte(pathKey(path)))

	return slug + "-" + hex.EncodeToString(sum[:4])
}

// composeEnv is wat een commando in dir aan omgeving extra krijgt. Niets in de hoofdwerkmap: daar
// hoort `docker compose` dezelfde containers te vinden als in de eigen terminal van de gebruiker. En
// niets als de gebruiker de naam zelf koos, want de variabele gaat bij compose voor op .env en op
// `name:` in het compose-bestand.
func composeEnv(main, dir, command string) []string {
	if samePath(dir, main) || os.Getenv(composeVariable) != "" || namesComposeProject(dir, command) {
		return nil
	}

	return []string{composeVariable + "=" + composeProject(dir)}
}

// namesComposeProject zegt of .env of een compose-bestand in dir een projectnaam geeft. Gekeken wordt
// naar de standaardbestanden, die in COMPOSE_FILE en de .yml- en .yaml-bestanden die command noemt.
// os.Root houdt alles buiten dir tegen.
func namesComposeProject(dir, command string) bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer func() {
		if err := root.Close(); err != nil {
			slog.Debug("closing the worktree folder", "error", err)
		}
	}()

	dotEnv := readStart(root, ".env")
	if dotEnvProject.Match(dotEnv) {
		return true
	}

	files := []string{
		"compose.yaml", "compose.yml", "compose.override.yaml", "compose.override.yml",
		"docker-compose.yaml", "docker-compose.yml", "docker-compose.override.yaml", "docker-compose.override.yml",
	}
	files = append(files, filepath.SplitList(os.Getenv("COMPOSE_FILE"))...)
	if found := dotEnvFiles.FindSubmatch(dotEnv); found != nil {
		files = append(files, filepath.SplitList(strings.TrimSpace(string(found[1])))...)
	}
	words := strings.FieldsFunc(command, func(r rune) bool { return strings.ContainsRune(" \t\"'=&|;<>()", r) })
	for _, word := range words {
		if ext := strings.ToLower(filepath.Ext(word)); ext == ".yml" || ext == ".yaml" {
			files = append(files, word)
		}
	}

	return slices.ContainsFunc(files, func(file string) bool { return composeName.Match(readStart(root, file)) })
}

// readStart is het begin van het bestand name in root, zonder BOM; leeg als het niet te lezen is.
func readStart(root *os.Root, name string) []byte {
	file, err := root.Open(filepath.Clean(name))
	if err != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(file, maxComposeBytes))
	if errors.Join(err, file.Close()) != nil {
		return nil
	}

	return bytes.TrimPrefix(data, []byte(utf8BOM))
}
