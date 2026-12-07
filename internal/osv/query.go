package osv

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"git-client-mx/internal/registry"
)

// maxAdvisories is hoeveel meldingen er per pakketversie getoond worden.
const maxAdvisories = 10

// Package is een pakket om na te kijken. Version is leeg als niet vaststaat welke versie het wordt.
type Package struct {
	Name    string
	Version string
}

// Advisory is een melding over een pakket.
type Advisory struct {
	ID  string `json:"id"`
	URL string `json:"url"`
	// Summary en Severity komen uit de export; leeg als die niets zegt.
	Summary  string `json:"summary"`
	Severity string `json:"severity"`
	// Fixed zijn de versies waarin het volgens de melding opgelost is.
	Fixed []string `json:"fixed"`
	// Malicious is een melding over een kwaadaardig pakket (MAL-).
	Malicious bool `json:"malicious"`
}

// Match is wat de database over een Package zegt.
type Match struct {
	// Affected zijn de meldingen die voor deze versie gelden. Zonder versie: alleen die voor elke versie.
	Affected []Advisory
	// Uncertain zijn de meldingen waarvan niet te zeggen is of ze gelden: de versie is onbekend of niet
	// te vergelijken.
	Uncertain []Advisory
	// MoreAffected en MoreUncertain tellen wat niet in de lijsten past.
	MoreAffected  int
	MoreUncertain int
}

func (m *Match) add(advisory Advisory, outcome verdict) {
	list, more := &m.Affected, &m.MoreAffected
	if outcome == unsure {
		list, more = &m.Uncertain, &m.MoreUncertain
	}
	if slices.ContainsFunc(*list, func(have Advisory) bool { return have.ID == advisory.ID }) {
		return
	}
	// Kwaadaardig gaat voorop: die mag niet buiten de lijst vallen.
	if advisory.Malicious {
		*list = slices.Insert(*list, 0, advisory)
	} else {
		*list = append(*list, advisory)
	}
	if len(*list) > maxAdvisories {
		*list = (*list)[:maxAdvisories]
		*more++
	}
}

// ErrNotDownloaded zegt dat er van het ecosysteem nog geen kopie is.
var ErrNotDownloaded = errors.New("the vulnerability database of this ecosystem is not downloaded")

// Query zoekt de pakketten van eco op in de kopie; de uitkomsten staan in dezelfde volgorde. De index
// wordt regel voor regel gelezen en alleen de regels van een gevraagde naam worden uitgepakt.
func (s *Store) Query(ctx context.Context, eco registry.Ecosystem, packages []Package) ([]Match, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	file, err := os.Open(s.indexPath(eco))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotDownloaded
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	wanted := map[string][]int{}
	for i, pkg := range packages {
		name := Canonical(eco, pkg.Name)
		wanted[name] = append(wanted[name], i)
	}
	matches := make([]Match, len(packages))

	reader := bufio.NewReaderSize(file, 1<<16)
	for lines := 0; ; lines++ {
		if lines%10_000 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		line, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return matches, nil
		}
		if err != nil {
			return nil, err
		}
		name, rest, _ := bytes.Cut(line, []byte{'\t'})
		indexes := wanted[string(name)]
		if len(indexes) == 0 {
			continue
		}
		var found entry
		if json.Unmarshal(rest, &found) != nil {
			return nil, errors.New("the vulnerability database is damaged; download it again")
		}
		for _, i := range indexes {
			if outcome := judge(eco, found, packages[i].Version); outcome != miss {
				matches[i].add(advisoryOf(found), outcome)
			}
		}
	}
}

func advisoryOf(found entry) Advisory {
	advisory := Advisory{
		ID: found.ID, URL: Page(found.ID), Summary: found.Summary, Severity: found.Severity,
		Fixed: []string{}, Malicious: strings.HasPrefix(found.ID, "MAL-"),
	}
	for _, ranged := range found.Ranges {
		for _, event := range ranged.Events {
			if event[0] == "fixed" && len(advisory.Fixed) < 5 && !slices.Contains(advisory.Fixed, event[1]) {
				advisory.Fixed = append(advisory.Fixed, event[1])
			}
		}
	}

	return advisory
}
