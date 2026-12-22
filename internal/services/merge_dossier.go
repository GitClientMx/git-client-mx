package services

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
)

// Het merge-dossier van een agent-branch (ROADMAP 24): bij het mergen het hele verhaal in één
// paneel. De vragen en de aanpak uit refs/notes/agents (record_intent) bij de commits sinds de
// basis, wat de agent via report_status meldde, en uit de merge-wachtrij de proef-merge, de tests
// en de review. Daaruit een merge-commitbericht dat zegt waarom, niet alleen welke branch: van
// Claude als er een API-sleutel is, anders een sjabloon.
//
// Waar het bericht van de wachtrij gemaakt wordt: bij de proef-merge. Land zet met een
// fast-forward precies de geteste commit in de basis, en het bericht hoort bij die commit: een
// ander bericht is een andere hash. Dus maakt de wachtrij het bericht vóór de tests, en zit het in
// wat getest wordt. Kiest de gebruiker een ander bericht (SetMessage), dan maakt de wachtrij een
// nieuwe proef-merge en test hij opnieuw. Bewust niet: dezelfde tree met een nieuw bericht laten
// landen zonder opnieuw te testen. De inhoud is dan gelijk, maar wat landt is niet meer de commit
// die getest is.

const (
	// MaxDossierCommits is hoeveel commits het dossier toont; More telt de rest.
	MaxDossierCommits = 100
	// MaxMergeMessage is het langste merge-commitbericht, in tekens.
	MaxMergeMessage = 10_000
	// maxSubject: een onderwerpregel past graag in 72 tekens.
	maxSubject = 72
	// maxTemplateRequests, maxTemplateCommits en maxTemplateApproach houden het sjabloon kort.
	maxTemplateRequests = 5
	maxTemplateCommits  = 20
	maxTemplateApproach = 400
	// messageTimeout is hoe lang Claude over een bericht mag doen; daarna het sjabloon.
	messageTimeout = 90 * time.Second
)

// MergeDossier is het verhaal van een agent-branch, voor het paneel vóór het mergen.
type MergeDossier struct {
	// Path is de worktree van de agent; Name de naam van de map.
	Path   string `json:"path"`
	Name   string `json:"name"`
	Branch string `json:"branch"`
	// Base is de branch waarin gemerged wordt: die van de tab. Leeg bij een detached HEAD.
	Base string `json:"base"`
	// BaseCommit en Head zijn de commits waartussen het dossier loopt: in de wachtrij die van de
	// proef-merge, anders de basis en de branch zoals ze nu zijn.
	BaseCommit string `json:"baseCommit"`
	Head       string `json:"head"`
	// Commits zijn de eigen commits sinds de basis, de oudste eerst, zonder merges; hoogstens
	// MaxDossierCommits. More zegt hoeveel er nog meer zijn.
	Commits []DossierCommit `json:"commits"`
	More    int             `json:"more"`
	// Requests zijn de vragen uit refs/notes/agents, in de volgorde van de commits, elk één keer.
	Requests []DossierRequest `json:"requests"`
	// Files, Insertions en Deletions zijn wat de merge binnenbrengt.
	Files      int `json:"files"`
	Insertions int `json:"insertions"`
	Deletions  int `json:"deletions"`
	// Status is de laatste melding van de agent via report_status; nil als hij niets meldde.
	Status *AgentStatus `json:"status"`
	// Queue is de branch in de merge-wachtrij: de proef-merge, de tests en de review. nil als hij
	// er niet in staat.
	Queue *QueueItem `json:"queue"`
	// Message is het merge-commitbericht. Heeft de wachtrij een proef-merge, dan is het diens
	// bericht: precies wat landt. Anders een sjabloon uit dit dossier, om aan te passen.
	Message string `json:"message"`
	// CustomMessage zegt dat de gebruiker het bericht van de proef-merge zelf koos (SetMessage).
	CustomMessage bool `json:"customMessage"`
	// Scope zegt welke bestanden buiten de genoemde bestanden van de opdracht vallen (dossier_scope.go).
	Scope DossierScope `json:"scope"`
	// Hotspots zijn de bestanden van de merge die vaak veranderen, door veel mensen of in veel fixes
	// (hotspots.go): een risk hint, geen oordeel. Leeg zonder HotspotService of bij een fout.
	Hotspots DiffHotspots `json:"hotspots"`
}

// DossierCommit is één commit van de branch.
type DossierCommit struct {
	Hash       string    `json:"hash"`
	Subject    string    `json:"subject"`
	AuthorName string    `json:"authorName"`
	AuthorTime time.Time `json:"authorTime"`
	// Intent zegt of er een vraag bij de commit staat; die staat in Requests.
	Intent bool `json:"intent"`
}

// DossierRequest is één vraag aan de agent, met hoe hij het aanpakte, over alle commits heen.
type DossierRequest struct {
	Request string `json:"request"`
	// Approaches zijn de uitleg van de aanpak bij deze vraag, elk één keer.
	Approaches []string `json:"approaches"`
	// Commits zijn de hashes van de commits met deze vraag.
	Commits []string `json:"commits"`
	// Inherited: de vraag hoort alleen bij commits van de agent-branch waarop deze voortbouwt, niet bij werk van deze agent.
	Inherited bool `json:"inherited"`
}

// MergeMessageWriter laat Claude een merge-commitbericht schrijven uit een dossier; in de
// desktop-app het assistant-pakket. Een fout, zoals geen API-sleutel, betekent het sjabloon.
type MergeMessageWriter interface {
	WriteMergeMessage(ctx context.Context, root string, dossier MergeDossier) (string, error)
}

// DossierService verzamelt het merge-dossier van een agent-branch, en schrijft daaruit het
// merge-commitbericht, ook voor de proef-merges van de wachtrij.
type DossierService struct {
	workspace *Workspace
	worktrees *WorktreeService
	statuses  *AgentStatuses
	queue     *MergeQueue
	writer    MergeMessageWriter
	scopes    ScopeChecker
	hotspots  *HotspotService
}

// NewDossierService maakt een DossierService. queue mag nil zijn; anders maakt de wachtrij voortaan
// het bericht van zijn proef-merges uit het dossier. writer nil betekent altijd het sjabloon.
// Maak hem voordat er iets in de wachtrij komt.
func NewDossierService(workspace *Workspace, worktrees *WorktreeService, statuses *AgentStatuses, queue *MergeQueue, writer MergeMessageWriter) *DossierService {
	s := &DossierService{workspace: workspace, worktrees: worktrees, statuses: statuses, queue: queue, writer: writer}
	if queue != nil {
		queue.messages = s
	}

	return s
}

// Dossier geeft het dossier van de worktree op path, voor een merge in de branch van root. Staat
// hij in de merge-wachtrij met een proef-merge, dan loopt het dossier over wat getest is.
func (s *DossierService) Dossier(ctx context.Context, root, path string) (MergeDossier, error) {
	wt, err := s.worktrees.find(ctx, root, path)
	if err != nil {
		return MergeDossier{}, err
	}
	switch {
	case wt.Prunable:
		return MergeDossier{}, &Error{Code: CodeNotFound, Detail: wt.Path}
	case wt.Branch == "":
		return MergeDossier{}, invalidArgument("the worktree has no branch: " + filepath.Base(wt.Path))
	case samePath(wt.Path, root):
		return MergeDossier{}, invalidArgument("the worktree of the base branch cannot be merged into itself")
	}
	head, err := s.workspace.git.Head(ctx, root)
	if err != nil {
		return MergeDossier{}, toError(err)
	}

	dossier := MergeDossier{Path: wt.Path, Name: filepath.Base(wt.Path), Branch: wt.Branch, Base: head.Branch, BaseCommit: head.Commit, Head: wt.Head}
	var custom bool
	if s.queue != nil {
		if item, chosen, ok := s.queue.itemOf(ctx, root, wt.Path); ok {
			dossier.Queue = &item
			custom = chosen
			if item.Merge != "" {
				dossier.BaseCommit, dossier.Head = item.Base, item.Head
			}
		}
	}
	if dossier.BaseCommit == "" || dossier.Head == "" {
		return MergeDossier{}, invalidArgument("no commits to compare")
	}
	if err := s.collect(ctx, root, &dossier); err != nil {
		return MergeDossier{}, err
	}
	s.collectScope(ctx, root, &dossier)
	s.collectHotspots(ctx, root, &dossier)

	if dossier.Queue != nil && dossier.Queue.Merge != "" {
		dossier.Message, dossier.CustomMessage = dossier.Queue.Message, custom
	} else {
		dossier.Message = mergeMessageTemplate(dossier)
	}

	return dossier, nil
}

// SuggestMessage laat Claude het merge-commitbericht schrijven uit het dossier van de worktree op
// path. Zonder API-sleutel is de fout die van de assistent; het paneel houdt dan het sjabloon.
func (s *DossierService) SuggestMessage(ctx context.Context, root, path string) (string, error) {
	dossier, err := s.Dossier(ctx, root, path)
	if err != nil {
		return "", err
	}
	if s.writer == nil {
		return "", &Error{Code: CodeUnsupported, Detail: "Claude is not available here"}
	}

	message, err := s.writer.WriteMergeMessage(ctx, root, dossier)
	if err != nil {
		return "", toError(err)
	}
	message = cleanMergeMessage(message)
	if err := validMergeMessage(message); err != nil {
		return "", &Error{Code: CodeInternal, Detail: "Claude wrote an unusable message"}
	}

	return message, nil
}

// collect vult het dossier tussen BaseCommit en Head aan: de commits met hun vragen, de diffstat
// en de laatste melding van de agent.
func (s *DossierService) collect(ctx context.Context, root string, dossier *MergeDossier) error {
	runner := s.workspace.git
	commits, err := runner.RangeCommits(ctx, root, dossier.BaseCommit, dossier.Head)
	if err != nil {
		return toError(err)
	}
	if len(commits) > MaxDossierCommits {
		dossier.More = len(commits) - MaxDossierCommits
		commits = commits[:MaxDossierCommits]
	}

	hashes := make([]string, 0, len(commits))
	for _, commit := range commits {
		hashes = append(hashes, commit.Hash)
	}
	notes := s.workspace.intents(ctx, root, hashes)

	dossier.Commits = make([]DossierCommit, 0, len(commits))
	dossier.Requests = s.workspace.specRequests(ctx, root, dossier.Branch)
	for _, commit := range commits {
		note := notes[commit.Hash]
		dossier.Commits = append(dossier.Commits, DossierCommit{
			Hash:       commit.Hash,
			Subject:    commit.Subject,
			AuthorName: commit.AuthorName,
			AuthorTime: commit.AuthorTime,
			Intent:     note != "",
		})
		dossier.Requests = addRequests(dossier.Requests, commit.Hash, parseIntents(note))
	}
	s.markInherited(ctx, root, dossier)

	stat, err := runner.RangeStat(ctx, root, dossier.BaseCommit, dossier.Head)
	if err != nil {
		return toError(err)
	}
	dossier.Files, dossier.Insertions, dossier.Deletions = stat.Files, stat.Added, stat.Deleted

	if s.statuses != nil {
		if status, ok := s.statuses.get(dossier.Path); ok {
			dossier.Status = &status
		}
	}

	return nil
}

// markInherited zet Inherited bij de vragen van de agent-branch waarop deze voortbouwt. Zonder zo'n branch, of als die al weg
// is, blijft alles van deze agent.
func (s *DossierService) markInherited(ctx context.Context, root string, dossier *MergeDossier) {
	if s.worktrees == nil || len(dossier.Requests) == 0 {
		return
	}
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return
	}
	parents, err := s.worktrees.parents.AgentParents(main)
	if err != nil || parents[dossier.Branch] == "" {
		return
	}
	tip, err := s.worktrees.baseCommit(ctx, root, parents[dossier.Branch])
	if err != nil {
		return
	}
	fork, err := s.workspace.git.MergeBase(ctx, root, tip, dossier.Head)
	if err != nil || fork == "" {
		return
	}
	below, err := s.workspace.git.RangeCommits(ctx, root, dossier.BaseCommit, fork)
	if err != nil {
		return
	}

	hashes := make(map[string]bool, len(below))
	for _, commit := range below {
		hashes[commit.Hash] = true
	}
	for i := range dossier.Requests {
		request := &dossier.Requests[i]
		own := slices.ContainsFunc(request.Commits, func(hash string) bool { return !hashes[hash] })
		// Zonder commits is het de spec van deze branch zelf.
		request.Inherited = len(request.Commits) > 0 && !own
	}
}

// forQueue is het dossier van een item dat de wachtrij klaarzet, tussen zijn Base en Head. Wat niet
// te lezen is, ontbreekt: het bericht moet er hoe dan ook komen.
func (s *DossierService) forQueue(ctx context.Context, root string, item QueueItem) MergeDossier {
	dossier := MergeDossier{Path: item.Path, Name: item.Name, Branch: item.Branch, BaseCommit: item.Base, Head: item.Head}
	if head, err := s.workspace.git.Head(ctx, root); err == nil {
		dossier.Base = head.Branch
	}
	_ = s.collect(ctx, root, &dossier) //nolint:errcheck // Zie hierboven: dan een kaler sjabloon.

	return dossier
}

// write vraagt Claude om een bericht uit dossier; leeg als dat niet kan of niet bruikbaar is.
func (s *DossierService) write(ctx context.Context, root string, dossier MergeDossier) string {
	if s.writer == nil {
		return ""
	}

	ctx, cancel := context.WithTimeout(ctx, messageTimeout)
	defer cancel()

	message, err := s.writer.WriteMergeMessage(ctx, root, dossier)
	if err != nil {
		return ""
	}
	message = cleanMergeMessage(message)
	if validMergeMessage(message) != nil {
		return ""
	}

	return message
}

// trialMerge maakt de proef-merge van item op zijn Base, met het bericht dat zal landen: dat van de
// gebruiker (item.Message), anders een voorstel uit het dossier. Claude schrijft het voorstel als
// dat kan, maar pas als de merge schoon is: bij een conflict valt er niets te landen. Het bericht
// zit vóór de tests in de commit; zo landt precies wat getest is. Bij een schone merge staat het
// bericht daarna in item.Message.
func (q *MergeQueue) trialMerge(ctx context.Context, root string, item *QueueItem) (string, []string, error) {
	runner := q.workspace.git
	chosen := item.Message
	item.Message = ""

	message := chosen
	var dossier MergeDossier
	if message == "" {
		message = "Merge branch '" + item.Branch + "'"
		if q.messages != nil {
			dossier = q.messages.forQueue(ctx, root, *item)
			message = mergeMessageTemplate(dossier)
		}
	}

	merge, conflicts, err := runner.TrialMerge(ctx, root, item.Base, item.Head, message)
	if err != nil || len(conflicts) > 0 {
		return "", conflicts, err
	}

	// Dezelfde merge met het bericht van Claude: dezelfde tree en ouders, een andere commit.
	if chosen == "" && q.messages != nil {
		if better := q.messages.write(ctx, root, dossier); better != "" && better != message {
			if again, _, err := runner.TrialMerge(ctx, root, item.Base, item.Head, better); err == nil && again != "" {
				merge, message = again, better
			}
		}
	}
	item.Message = message

	return merge, nil, nil
}

// SetMessage kiest het merge-commitbericht van de worktree op path in de wachtrij; leeg laat de app
// het weer voorstellen. Het bericht zit in de proef-merge, en een ander bericht is een andere
// commit: het item begint dan opnieuw, met een nieuwe proef-merge en opnieuw de tests. Zo landt
// altijd precies de commit die getest is.
func (q *MergeQueue) SetMessage(ctx context.Context, root, path, message string) error {
	message = cleanMergeMessage(message)
	if message != "" {
		if err := validMergeMessage(message); err != nil {
			return err
		}
	}
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}

	q.mu.Lock()
	entry := rq.find(path)
	changed := false
	switch {
	case entry == nil, message == entry.message:
	case message != "" && entry.item.Merge != "" && entry.item.Message == message:
		// Dat is al het bericht van de proef-merge: voortaan vast, zonder nieuwe test.
		entry.message = message
	default:
		entry.message = message
		entry.restart()
		changed = true
	}
	q.mu.Unlock()

	if entry == nil {
		return &Error{Code: CodeNotFound, Detail: path}
	}
	if changed {
		q.changed(rq)
	}

	return nil
}

// itemOf geeft het item van de worktree op path in de wachtrij van root, en of de gebruiker het
// bericht koos. Een uitslag die niet meer klopt, begint eerst opnieuw (zie List).
func (q *MergeQueue) itemOf(ctx context.Context, root, path string) (QueueItem, bool, bool) {
	if _, err := q.List(ctx, root); err != nil {
		return QueueItem{}, false, false
	}
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return QueueItem{}, false, false
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	entry := rq.find(path)
	if entry == nil {
		return QueueItem{}, false, false
	}

	return entry.item, entry.message != "", true
}

// mergeMessageTemplate is het merge-commitbericht uit het dossier zonder Claude: de branch en de
// eerste vraag als onderwerp, daaronder de vragen met de aanpak, de laatste melding van de agent
// en de commits. Zonder vragen blijft het onderwerp dat van git.
func mergeMessageTemplate(dossier MergeDossier) string {
	var b strings.Builder

	subject := "Merge branch '" + dossier.Branch + "'"
	if len(dossier.Requests) > 0 {
		why, _, _ := strings.Cut(dossier.Requests[0].Request, "\n")
		room := max(maxSubject-utf8.RuneCountInString(subject)-3, 24)
		subject += ": " + textutil.Clip(strings.TrimSpace(why), room)
	}
	b.WriteString(subject)

	if len(dossier.Requests) > 0 {
		b.WriteString("\n\nWhy:")
		for _, request := range dossier.Requests[:min(len(dossier.Requests), maxTemplateRequests)] {
			b.WriteString("\n- " + indentLines(textutil.Clip(request.Request, MaxIntentRequest)))
			for _, approach := range request.Approaches {
				b.WriteString("\n  Approach: " + indentLines(textutil.Clip(approach, maxTemplateApproach)))
			}
		}
		if rest := len(dossier.Requests) - maxTemplateRequests; rest > 0 {
			fmt.Fprintf(&b, "\n- … and %d more", rest)
		}
	}

	if status := dossier.Status; status != nil && status.Message != "" {
		fmt.Fprintf(&b, "\n\nAgent reported (%s): %s", status.State, status.Message)
	}

	if total := len(dossier.Commits) + dossier.More; total > 0 {
		fmt.Fprintf(&b, "\n\nCommits (%d):", total)
		for _, commit := range dossier.Commits[:min(len(dossier.Commits), maxTemplateCommits)] {
			fmt.Fprintf(&b, "\n- %s %s", git.ShortHash(commit.Hash), commit.Subject)
		}
		if rest := total - maxTemplateCommits; rest > 0 {
			fmt.Fprintf(&b, "\n- … and %d more", rest)
		}
	}

	return b.String()
}

// indentLines laat de vervolgregels van text inspringen onder een opsommingsteken.
func indentLines(text string) string {
	return strings.ReplaceAll(text, "\n", "\n  ")
}

// intent is één vraag uit een note van record_intent.
type intent struct {
	request, approach string
}

// parseIntents leest de vragen uit een note van record_intent: per vraag "Request: …" en
// eventueel "Approach: …", meer vragen onder elkaar met een lege regel ertussen. Een regel die met
// geen van beide begint, hoort bij het veld erboven. Tekst die iemand zelf in de note zette,
// zonder "Request:", telt als vraag.
func parseIntents(note string) []intent {
	var result []intent
	inApproach := false
	for line := range strings.SplitSeq(strings.ReplaceAll(note, "\r\n", "\n"), "\n") {
		last := len(result) - 1
		switch {
		case strings.HasPrefix(line, "Request:"):
			result = append(result, intent{request: strings.TrimPrefix(line, "Request:")})
			inApproach = false
		case strings.HasPrefix(line, "Approach:") && last >= 0 && !inApproach:
			result[last].approach = strings.TrimPrefix(line, "Approach:")
			inApproach = true
		case last >= 0 && inApproach:
			result[last].approach += "\n" + line
		case last >= 0:
			result[last].request += "\n" + line
		case strings.TrimSpace(line) != "":
			result = append(result, intent{request: line})
		}
	}

	for i := range result {
		result[i].request = strings.TrimSpace(result[i].request)
		result[i].approach = strings.TrimSpace(result[i].approach)
	}

	return slices.DeleteFunc(result, func(in intent) bool { return in.request == "" })
}

// addRequests voegt de vragen van één commit toe; een vraag die er al is, krijgt de commit en de
// aanpak erbij.
func addRequests(requests []DossierRequest, commit string, intents []intent) []DossierRequest {
	for _, in := range intents {
		index := slices.IndexFunc(requests, func(r DossierRequest) bool { return r.Request == in.request })
		if index < 0 {
			requests = append(requests, DossierRequest{Request: in.request, Approaches: []string{}, Commits: []string{}})
			index = len(requests) - 1
		}
		request := &requests[index]
		if in.approach != "" && !slices.Contains(request.Approaches, in.approach) {
			request.Approaches = append(request.Approaches, in.approach)
		}
		if !slices.Contains(request.Commits, commit) {
			request.Commits = append(request.Commits, commit)
		}
	}

	return requests
}

// cleanMergeMessage maakt van \r\n een \n, haalt witruimte rondom weg en maakt onzichtbare
// opmaaktekens zichtbaar (textutil.Reveal). Claude schrijft het voorstel uit tekst van derden, en
// wat in main landt, lezen de volgende agents; de gebruiker ziet in de wachtrij wat er staat.
func cleanMergeMessage(message string) string {
	return textutil.Reveal(strings.TrimSpace(strings.ReplaceAll(message, "\r\n", "\n")))
}

// validMergeMessage controleert een merge-commitbericht: er staat iets, het is niet te lang, en het
// heeft geen stuurtekens behalve regeleinden en tabs.
func validMergeMessage(message string) error {
	if message == "" {
		return invalidArgument("the merge message is empty")
	}
	if !utf8.ValidString(message) || utf8.RuneCountInString(message) > MaxMergeMessage {
		return invalidArgument(fmt.Sprintf("the merge message must be valid text of at most %d characters", MaxMergeMessage))
	}
	if strings.ContainsFunc(message, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return invalidArgument("the merge message cannot contain control characters")
	}

	return nil
}
