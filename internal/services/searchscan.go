package services

import (
	"context"
	"sync"
	"sync/atomic"

	"git-client-mx/internal/git"
)

// defaultScanChunk is hoeveel commits git per keer doorzoekt. Klein genoeg voor een stap die snel klaar is
// (en voor voortgang en afbreken), groot genoeg dat het starten van git er niet door gaat tellen.
const defaultScanChunk = 500

// SearchProgress is hoe ver een zoekopdracht in de wijzigingen is.
type SearchProgress struct {
	// Checked is het aantal commits dat al doorzocht is, Total het aantal dat er in totaal is.
	// Total is 0 zolang de lijst van commits er nog niet is, of als er niet in stappen gezocht wordt.
	Checked int `json:"checked"`
	Total   int `json:"total"`
}

// searchSession is een zoekopdracht in de wijzigingen die pagina na pagina doorgaat: de lijst van
// commits, hoe ver daarvan doorzocht is, en de treffers die nog niet in een pagina zaten.
type searchSession struct {
	query HistoryQuery

	// delivered is hoeveel treffers de pagina's tot nu toe gaven; onder searchMu van de service.
	delivered int

	checked atomic.Int64
	total   atomic.Int64

	// mu houdt de aanroepen van deze sessie op volgorde; de rest hieronder hoort erbij.
	mu      sync.Mutex
	hashes  []string
	loaded  bool
	pos     int
	pending []git.Commit
	// skip is hoeveel treffers nog overgeslagen moeten worden: een sessie die midden in de
	// resultaten begint (na een herstart) moet eerst tot de gevraagde offset zoeken.
	skip int
}

// SearchProgress geeft hoe ver de laatste zoekopdracht in de wijzigingen van root is. De
// frontend vraagt dit tijdens het zoeken, want git zelf geeft geen voortgang.
func (s *HistoryService) SearchProgress(root string) SearchProgress {
	s.searchMu.Lock()
	session := s.searches[root]
	s.searchMu.Unlock()

	if session == nil {
		return SearchProgress{}
	}

	return SearchProgress{Checked: int(session.checked.Load()), Total: int(session.total.Load())}
}

// searchSessionFor geeft de sessie die bij deze pagina past: dezelfde zoekopdracht die bij offset
// ophield, of een nieuwe.
func (s *HistoryService) searchSessionFor(root string, query HistoryQuery, offset int) *searchSession {
	s.searchMu.Lock()
	defer s.searchMu.Unlock()

	if session := s.searches[root]; session != nil && offset > 0 && session.query.same(query) && session.delivered == offset {
		return session
	}

	// Een nieuwe zoekopdracht, of de eerste pagina (de repository kan veranderd zijn).
	session := &searchSession{query: query, skip: offset, delivered: 0}
	s.searches[root] = session

	return session
}

// scanPage geeft een pagina van een zoekopdracht in de wijzigingen, zonder graph, door stap voor
// stap commits te doorzoeken tot er genoeg treffers zijn. Een volgende pagina gaat verder bij de
// eerstvolgende commit in plaats van opnieuw te beginnen.
func (s *HistoryService) scanPage(ctx context.Context, root string, query HistoryQuery, offset, limit int) (LogPage, error) {
	session := s.searchSessionFor(root, query, offset)
	opt := query.options()

	session.mu.Lock()
	defer session.mu.Unlock()

	if !session.loaded {
		hashes, err := s.workspace.git.RevList(ctx, root, opt)
		if err != nil {
			return LogPage{}, toError(err)
		}

		session.hashes = hashes
		session.loaded = true
		session.total.Store(int64(len(hashes)))
	}

	// Eén extra, om te weten of er meer is.
	for len(session.pending) <= limit && session.pos < len(session.hashes) {
		end := min(session.pos+s.scanChunk, len(session.hashes))

		found, err := s.workspace.git.LogAmong(ctx, root, session.hashes[session.pos:end], opt)
		if err != nil {
			return LogPage{}, toError(err)
		}

		// Pas als het stuk gelukt is: bij afbreken blijft de sessie zoals ze was.
		session.pos = end
		session.checked.Store(int64(end))

		if session.skip > 0 {
			dropped := min(session.skip, len(found))
			session.skip -= dropped
			found = found[dropped:]
		}
		session.pending = append(session.pending, found...)
	}

	if err := ctx.Err(); err != nil {
		return LogPage{}, toError(err)
	}

	count := min(len(session.pending), limit)
	page := LogPage{HasMore: len(session.pending) > limit, Entries: make([]LogEntry, 0, count)}

	for _, c := range session.pending[:count] {
		page.Entries = append(page.Entries, toLogEntry(c))
	}
	session.pending = session.pending[count:]
	s.workspace.tagOrigins(ctx, root, &page)

	s.searchMu.Lock()
	session.delivered = offset + count
	s.searchMu.Unlock()

	return page, nil
}
