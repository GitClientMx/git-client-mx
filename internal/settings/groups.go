package settings

import (
	"errors"
	"slices"
	"strings"
)

// RepositoryGroup is een groep repositories: een naam en een lijst mappen. Een groep open je in één keer als tabs, en Fetch en de
// pagina Across repositories werken per groep. De mappen staan zoals de gebruiker ze koos; een map die verdwenen is, blijft
// staan tot de gebruiker hem zelf haalt.
type RepositoryGroup struct {
	Name  string   `json:"name"`
	Paths []string `json:"paths"`
}

// De redenen waarom een wijziging van groepen niet kan.
var (
	// ErrGroupName: de naam is leeg of te lang.
	ErrGroupName = errors.New("settings: group name is empty or too long")
	// ErrGroupExists: er is al een groep met deze naam.
	ErrGroupExists = errors.New("settings: a group with this name exists")
	// ErrNoGroup: er is geen groep met deze naam.
	ErrNoGroup = errors.New("settings: no such group")
)

// MaxGroupName is de langste naam van een groep.
const MaxGroupName = 60

// cleanGroupName haalt de witruimte weg en keurt de naam af als hij leeg of te lang is.
func cleanGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > MaxGroupName {
		return "", ErrGroupName
	}

	return name, nil
}

// groupIndex zoekt de groep met deze naam, zonder op hoofdletters te letten; -1 als er geen is.
func groupIndex(groups []RepositoryGroup, name string) int {
	return slices.IndexFunc(groups, func(group RepositoryGroup) bool { return strings.EqualFold(group.Name, name) })
}

func cloneGroups(groups []RepositoryGroup) []RepositoryGroup {
	out := make([]RepositoryGroup, 0, len(groups))
	for _, group := range groups {
		out = append(out, RepositoryGroup{Name: group.Name, Paths: append([]string{}, group.Paths...)})
	}

	return out
}

// RepositoryGroups geeft de groepen, in de volgorde waarin ze gemaakt zijn.
func (s *Store) RepositoryGroups() ([]RepositoryGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return nil, err
	}

	return cloneGroups(d.RepositoryGroups), nil
}

// changeGroups laat change de groepen aanpassen en bewaart het resultaat.
func (s *Store) changeGroups(change func(groups []RepositoryGroup) ([]RepositoryGroup, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return err
	}

	groups, err := change(cloneGroups(d.RepositoryGroups))
	if err != nil {
		return err
	}
	d.RepositoryGroups = groups

	return s.save(d)
}

// CreateRepositoryGroup maakt een lege groep.
func (s *Store) CreateRepositoryGroup(name string) error {
	name, err := cleanGroupName(name)
	if err != nil {
		return err
	}

	return s.changeGroups(func(groups []RepositoryGroup) ([]RepositoryGroup, error) {
		if groupIndex(groups, name) >= 0 {
			return nil, ErrGroupExists
		}

		return append(groups, RepositoryGroup{Name: name, Paths: []string{}}), nil
	})
}

// RenameRepositoryGroup geeft een groep een andere naam. Alleen de hoofdletters veranderen mag.
func (s *Store) RenameRepositoryGroup(name, to string) error {
	to, err := cleanGroupName(to)
	if err != nil {
		return err
	}

	return s.changeGroups(func(groups []RepositoryGroup) ([]RepositoryGroup, error) {
		index := groupIndex(groups, name)
		if index < 0 {
			return nil, ErrNoGroup
		}
		if other := groupIndex(groups, to); other >= 0 && other != index {
			return nil, ErrGroupExists
		}
		groups[index].Name = to

		return groups, nil
	})
}

// DeleteRepositoryGroup haalt een groep weg; de mappen blijven staan.
func (s *Store) DeleteRepositoryGroup(name string) error {
	return s.changeGroups(func(groups []RepositoryGroup) ([]RepositoryGroup, error) {
		index := groupIndex(groups, name)
		if index < 0 {
			return nil, ErrNoGroup
		}

		return slices.Delete(groups, index, index+1), nil
	})
}

// AddToRepositoryGroup zet een map in de groep; een map die er al in staat, komt er niet twee keer in.
func (s *Store) AddToRepositoryGroup(name, path string) error {
	return s.changeGroups(func(groups []RepositoryGroup) ([]RepositoryGroup, error) {
		index := groupIndex(groups, name)
		if index < 0 {
			return nil, ErrNoGroup
		}
		if !slices.ContainsFunc(groups[index].Paths, func(have string) bool { return repositoryKey(have) == repositoryKey(path) }) {
			groups[index].Paths = append(groups[index].Paths, path)
		}

		return groups, nil
	})
}

// RemoveFromRepositoryGroup haalt een map uit de groep. Een map die er niet in staat, is geen fout.
func (s *Store) RemoveFromRepositoryGroup(name, path string) error {
	return s.changeGroups(func(groups []RepositoryGroup) ([]RepositoryGroup, error) {
		index := groupIndex(groups, name)
		if index < 0 {
			return nil, ErrNoGroup
		}
		groups[index].Paths = slices.DeleteFunc(groups[index].Paths, func(have string) bool { return repositoryKey(have) == repositoryKey(path) })

		return groups, nil
	})
}
