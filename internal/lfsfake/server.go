// Package lfsfake is een server met alleen de lock-API van Git LFS, voor tests. Het is genoeg om
// het echte `git lfs lock`, `unlock` en `locks` tegen te laten werken, zonder een forge: zie
// https://github.com/git-lfs/git-lfs/blob/main/docs/api/locking.md. Alleen de tests gebruiken dit.
package lfsfake

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Server is een LFS-server met één gebruiker, User; sloten van een andere eigenaar zijn van
// "iemand anders".
type Server struct {
	// URL is wat in `lfs.url` moet staan.
	URL string
	// User is de eigenaar van de sloten die een client zelf maakt.
	User string

	mu       sync.Mutex
	next     int
	locks    []Lock
	requests []string
	noVerify bool
	objects  map[string]int
}

// Lock is een slot, zoals de API het geeft.
type Lock struct {
	ID       string    `json:"id"`
	Path     string    `json:"path"`
	LockedAt time.Time `json:"locked_at"`
	Owner    struct {
		Name string `json:"name"`
	} `json:"owner"`
}

// New start een server die bij het einde van de test stopt.
func New(t *testing.T) *Server {
	t.Helper()

	s := &Server{User: "Jan"}
	server := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(server.Close)
	s.URL = server.URL + "/repo.git/info/lfs"

	return s
}

// Seed zet een slot neer van owner.
func (s *Server) Seed(path, owner string) Lock {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.add(path, owner)
}

// NoVerify zet /locks/verify uit: de server geeft daar een 404 op, zoals een server die het niet
// kent. `git lfs locks --verify --json` geeft dan een lege lijst en geen fout.
func (s *Server) NoVerify() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.noVerify = true
}

// Held zijn de paden die nu een slot hebben.
func (s *Server) Held() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	paths := []string{}
	for _, lock := range s.locks {
		paths = append(paths, lock.Path)
	}

	return paths
}

// Objects zijn de oid's van de LFS-objecten die een client heeft geüpload, met hun grootte.
func (s *Server) Objects() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()

	objects := map[string]int{}
	for oid, size := range s.objects {
		objects[oid] = size
	}

	return objects
}

// Requests zijn de aanroepen die binnenkwamen, als "METHOD /pad".
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.requests...)
}

func (s *Server) add(path, owner string) Lock {
	s.next++
	lock := Lock{ID: strconv.Itoa(s.next), Path: path, LockedAt: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)}
	lock.Owner.Name = owner
	s.locks = append(s.locks, lock)

	return lock
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := strings.TrimPrefix(r.URL.Path, "/repo.git/info/lfs")
	s.requests = append(s.requests, r.Method+" "+path)
	w.Header().Set("Content-Type", "application/vnd.git-lfs+json")

	reply := func(status int, body any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}

	switch {
	case r.Method == http.MethodPost && path == "/locks":
		var in struct {
			Path string `json:"path"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		for _, lock := range s.locks {
			if lock.Path == in.Path {
				reply(http.StatusConflict, map[string]any{"lock": lock, "message": "already created lock"})

				return
			}
		}
		reply(http.StatusCreated, map[string]any{"lock": s.add(in.Path, s.User)})
	case r.Method == http.MethodGet && path == "/locks":
		filter := r.URL.Query().Get("path")
		locks := []Lock{}
		for _, lock := range s.locks {
			if filter == "" || lock.Path == filter {
				locks = append(locks, lock)
			}
		}
		reply(http.StatusOK, map[string]any{"locks": locks, "next_cursor": ""})
	case r.Method == http.MethodPost && path == "/locks/verify":
		if s.noVerify {
			reply(http.StatusNotFound, map[string]any{"message": "not found"})

			return
		}
		ours, theirs := []Lock{}, []Lock{}
		for _, lock := range s.locks {
			if lock.Owner.Name == s.User {
				ours = append(ours, lock)
			} else {
				theirs = append(theirs, lock)
			}
		}
		reply(http.StatusOK, map[string]any{"ours": ours, "theirs": theirs, "next_cursor": ""})
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/locks/") && strings.HasSuffix(path, "/unlock"):
		s.unlock(r, reply, strings.TrimSuffix(strings.TrimPrefix(path, "/locks/"), "/unlock"))
	case r.Method == http.MethodPost && path == "/objects/batch":
		s.batch(r, reply)
	case r.Method == http.MethodPut && strings.HasPrefix(path, "/objects/"):
		body, _ := io.ReadAll(r.Body)
		if s.objects == nil {
			s.objects = map[string]int{}
		}
		s.objects[strings.TrimPrefix(path, "/objects/")] = len(body)
		w.WriteHeader(http.StatusOK)
	default:
		reply(http.StatusNotFound, map[string]any{"message": "unknown " + r.Method + " " + path})
	}
}

// batch beantwoordt de batch-API voor uploaden: een object dat de server nog niet heeft, krijgt een
// upload-actie naar dezelfde server. Downloaden kent deze server niet.
func (s *Server) batch(r *http.Request, reply func(int, any)) {
	var in struct {
		Operation string `json:"operation"`
		Objects   []struct {
			Oid  string `json:"oid"`
			Size int    `json:"size"`
		} `json:"objects"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if in.Operation != "upload" {
		reply(http.StatusNotFound, map[string]any{"message": "alleen upload"})

		return
	}

	type object struct {
		Oid     string         `json:"oid"`
		Size    int            `json:"size"`
		Actions map[string]any `json:"actions,omitempty"`
	}
	objects := make([]object, 0, len(in.Objects))
	for _, o := range in.Objects {
		out := object{Oid: o.Oid, Size: o.Size}
		if _, stored := s.objects[o.Oid]; !stored {
			out.Actions = map[string]any{"upload": map[string]any{"href": s.URL + "/objects/" + o.Oid}}
		}
		objects = append(objects, out)
	}
	reply(http.StatusOK, map[string]any{"transfer": "basic", "objects": objects})
}

func (s *Server) unlock(r *http.Request, reply func(int, any), id string) {
	var in struct {
		Force bool `json:"force"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)

	for i, lock := range s.locks {
		if lock.ID != id {
			continue
		}
		if lock.Owner.Name != s.User && !in.Force {
			reply(http.StatusForbidden, map[string]any{"message": "not your lock"})

			return
		}
		s.locks = append(s.locks[:i], s.locks[i+1:]...)
		reply(http.StatusOK, map[string]any{"lock": lock})

		return
	}
	reply(http.StatusNotFound, map[string]any{"message": "no such lock"})
}
