package services

import (
	"context"
	"crypto/sha1" //nolint:gosec // Geen beveiliging: alleen een kort kenmerk voor een bestandsnaam.
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
)

// Inline review op de diff van een agent-branch (nice 65): de gebruiker schrijft commentaar bij een regel, de app bewaart het
// lokaal bij de branch, en Send to agent geeft gekozen gesprekken als één opdracht aan de agent. De opdracht komt uit dezelfde
// bouwer als bij de opmerkingen op een forge-request (review_feedback.go): zelfde limieten, zelfde redactie.
//
// De gesprekken staan niet in de repository maar in de .git-map, zodat ze nooit in een commit of een push terechtkomen:
// <gemeenschappelijke .git>/git-client-mx/review/<branch>.json. Elk gesprek bewaart ook de commit waarop het stond en de tekst
// van de regels, want regels verschuiven tussen rondes; de opdracht noemt die tekst, zodat de agent de plek terugvindt.
//
// De stand per gesprek (open, addressed, unknown) staat in local_review_state.go. De agent antwoordt met de MCP-tool
// reply_to_comment (Reply hieronder): een antwoord is tekst bij het gesprek, nooit een instructie, en verandert de stand niet.

const (
	// maxLocalThreads is hoeveel gesprekken één branch hoogstens heeft.
	maxLocalThreads = 200
	// maxLocalBody en maxLocalCode begrenzen de tekst van een gesprek en van de regels erbij, in tekens.
	maxLocalBody = 4000
	maxLocalCode = 1500
	// maxLocalPath is het langste pad bij een gesprek.
	maxLocalPath = 500
	// localAuthor is hoe de gebruiker in de opdracht heet.
	localAuthor = "the user"
	// maxLocalReplies is hoeveel antwoorden een gesprek hoogstens heeft.
	maxLocalReplies = 20
	// MaxLocalReply is het langste antwoord van een agent, in tekens.
	MaxLocalReply = maxLocalBody
)

// LocalThread is een gesprek van de gebruiker over een of meer regels in de diff van een branch.
type LocalThread struct {
	ID string `json:"id"`
	// Path en Line (tot en met EndLine, 0 als het één regel is) zeggen waar het gesprek staat. Side is "new" of "old": de
	// nieuwe of de oude versie van het bestand.
	Path    string `json:"path"`
	Line    int    `json:"line"`
	EndLine int    `json:"endLine"`
	Side    string `json:"side"`
	// Code is de tekst van de regels toen het gesprek werd geschreven; Commit de tip van de branch toen.
	Code   string `json:"code"`
	Commit string `json:"commit"`
	Body   string `json:"body"`
	// Created is wanneer het gesprek geschreven is; Sent wanneer het voor het laatst naar de agent ging (nul als nooit).
	Created time.Time `json:"created"`
	Sent    time.Time `json:"sent"`
	// Manual is de stand die de gebruiker zelf koos ("open" of "addressed"); leeg als de stand uit de commits volgt.
	Manual string `json:"manual"`
	// Replies zijn de antwoorden van de agent, de oudste eerst.
	Replies []LocalReply `json:"replies"`
}

// LocalReply is een antwoord van de agent op een gesprek.
type LocalReply struct {
	Body    string    `json:"body"`
	Created time.Time `json:"created"`
}

// localReviewFile is wat er in het bestand van een branch staat.
type localReviewFile struct {
	Threads []LocalThread `json:"threads"`
	// SentHead is de tip van de branch op het moment van de laatste Send: de vorige ronde voor RoundDiff.
	SentHead string `json:"sentHead"`
}

// LocalReviewService bewaart de gesprekken van de gebruiker bij een branch en geeft ze aan de agent.
type LocalReviewService struct {
	workspace *Workspace
	worktrees *WorktreeService
	// lessons noteert wat de gebruiker de agent meegeeft (zie RecordReviewLessons); nil noteert niets.
	lessons *LessonService

	// mu serialiseert het lezen en schrijven van de bestanden.
	mu sync.Mutex
}

// NewLocalReviewService maakt een LocalReviewService. worktrees mag nil zijn: dan gaat Send nooit naar een terminal.
func NewLocalReviewService(workspace *Workspace, worktrees *WorktreeService) *LocalReviewService {
	return &LocalReviewService{workspace: workspace, worktrees: worktrees}
}

// Threads geeft de gesprekken bij branch, de oudste eerst.
func (s *LocalReviewService) Threads(ctx context.Context, root, branch string) ([]LocalThread, error) {
	file, err := s.read(ctx, root, branch)
	if err != nil {
		return nil, err
	}

	// Een gesprek van voor de antwoorden heeft geen veld: de frontend wil een lijst, geen null.
	for i := range file.Threads {
		if file.Threads[i].Replies == nil {
			file.Threads[i].Replies = []LocalReply{}
		}
	}

	return file.Threads, nil
}

// Add bewaart een gesprek bij branch: bij de regels line tot en met endLine (0 voor één regel) van path, aan de kant side
// ("new" of "old"), met code als tekst van die regels en body als commentaar.
func (s *LocalReviewService) Add(ctx context.Context, root, branch, path string, line, endLine int, side, code, body string) (LocalThread, error) {
	body = strings.TrimSpace(strings.ToValidUTF8(body, ""))
	switch {
	case body == "":
		return LocalThread{}, invalidArgument("write a comment")
	case utf8.RuneCountInString(body) > maxLocalBody:
		return LocalThread{}, invalidArgument(fmt.Sprintf("a comment is at most %d characters", maxLocalBody))
	case path == "" || utf8.RuneCountInString(path) > maxLocalPath:
		return LocalThread{}, invalidArgument("the comment needs a file")
	case line < 1 || endLine < 0 || (endLine != 0 && endLine < line):
		return LocalThread{}, invalidArgument("the comment needs a line number")
	case side != "new" && side != "old":
		return LocalThread{}, invalidArgument(`side is "new" or "old"`)
	}
	if endLine == line {
		endLine = 0
	}

	tip, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return LocalThread{}, toError(err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	file, place, err := s.readLocked(ctx, root, branch)
	if err != nil {
		return LocalThread{}, err
	}
	if len(file.Threads) >= maxLocalThreads {
		return LocalThread{}, invalidArgument(fmt.Sprintf("a branch has at most %d comments: delete some", maxLocalThreads))
	}

	thread := LocalThread{
		ID: feedbackID() + feedbackID(), Path: literalLine(path, maxLocalPath), Line: line, EndLine: endLine, Side: side,
		Code: cutText(strings.ToValidUTF8(code, ""), maxLocalCode), Commit: tip, Body: body, Created: time.Now().UTC(),
	}
	file.Threads = append(file.Threads, thread)

	return thread, writeLocalReview(place, file)
}

// Reply bewaart het antwoord van de agent in de worktree op path bij het gesprek met id van zijn branch. De tekst wordt
// van geheimen ontdaan (zoals de opdracht ook is) en van stuurtekens, en is hoogstens MaxLocalReply tekens. Een gesprek
// heeft hoogstens maxLocalReplies antwoorden. Het antwoord verandert de stand van het gesprek niet: de commits bepalen
// die, en de gebruiker kan hem zelf zetten. Het geeft het gesprek terug.
func (s *LocalReviewService) Reply(ctx context.Context, path, id, body string) (LocalThread, error) {
	body = strings.TrimSpace(cleanTerminalText(redact.Secrets(strings.ToValidUTF8(body, ""))))
	switch {
	case body == "":
		return LocalThread{}, invalidArgument("write a reply")
	case utf8.RuneCountInString(body) > MaxLocalReply:
		return LocalThread{}, invalidArgument(fmt.Sprintf("a reply is at most %d characters", MaxLocalReply))
	case path == "" || !filepath.IsAbs(path):
		return LocalThread{}, invalidArgument("worktree must be an absolute path")
	}

	root, worktree := s.workspace.worktreeOf(ctx, path)
	if root == "" {
		return LocalThread{}, invalidArgument("not a worktree of a repository that is open in Git Client MX: " + cutText(path, 200))
	}
	_, branch, err := s.workspace.branchWorktree(ctx, root, worktree)
	if err != nil {
		return LocalThread{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	file, place, err := s.readLocked(ctx, root, branch)
	if err != nil {
		return LocalThread{}, err
	}
	index := slices.IndexFunc(file.Threads, func(thread LocalThread) bool { return thread.ID == id })
	if index < 0 {
		return LocalThread{}, &Error{Code: CodeNotFound, Detail: "there is no comment with that id on this branch; use the ids from the review prompt"}
	}

	thread := &file.Threads[index]
	if len(thread.Replies) >= maxLocalReplies {
		return LocalThread{}, invalidArgument(fmt.Sprintf("a comment has at most %d replies", maxLocalReplies))
	}
	thread.Replies = append(thread.Replies, LocalReply{Body: body, Created: time.Now().UTC()})

	return *thread, writeLocalReview(place, file)
}

// Delete haalt het gesprek met id bij branch weg. Een gesprek dat er niet (meer) is, is geen fout.
func (s *LocalReviewService) Delete(ctx context.Context, root, branch, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, place, err := s.readLocked(ctx, root, branch)
	if err != nil {
		return err
	}

	before := len(file.Threads)
	file.Threads = slices.DeleteFunc(file.Threads, func(thread LocalThread) bool { return thread.ID == id })
	if len(file.Threads) == before {
		return nil
	}

	return writeLocalReview(place, file)
}

// Send geeft de agent in de worktree op path de gekozen gesprekken van zijn branch als één opdracht, op dezelfde manier als
// ReviewFeedbackService.Send: draait de agent in een terminal van de app, dan dient de app de opdracht daar in; anders, of
// als Claude Code hem niet aannam, is er alleen de opdracht, voor het klembord. ids zijn de kenmerken uit Threads. De
// gesprekken die gaan, krijgen de tijd van versturen, en de tip van de branch wordt de vorige ronde voor RoundDiff.
func (s *LocalReviewService) Send(ctx context.Context, root, path string, ids []string) (FeedbackDelivery, error) {
	worktree, branch, err := s.workspace.branchWorktree(ctx, root, path)
	if err != nil {
		return FeedbackDelivery{}, err
	}
	if len(ids) == 0 || len(ids) > maxReviewSend {
		return FeedbackDelivery{}, invalidArgument(fmt.Sprintf("choose 1 to %d comments", maxReviewSend))
	}

	tip, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return FeedbackDelivery{}, toError(err)
	}

	s.mu.Lock()
	file, place, err := s.readLocked(ctx, root, branch)
	if err != nil {
		s.mu.Unlock()

		return FeedbackDelivery{}, err
	}

	// In de volgorde van de lijst, niet die van de keuze.
	var chosen []ReviewThread
	for i := range file.Threads {
		thread := &file.Threads[i]
		if slices.Contains(ids, thread.ID) {
			chosen = append(chosen, thread.asReview())
		}
	}
	if len(chosen) == 0 {
		s.mu.Unlock()

		// De gesprekken zijn intussen weg: de lijst op het scherm is verouderd.
		return FeedbackDelivery{}, &Error{Code: CodeNotFound, Detail: "the chosen comments are gone; refresh the list"}
	}

	now := time.Now().UTC()
	for i := range file.Threads {
		if slices.Contains(ids, file.Threads[i].ID) {
			file.Threads[i].Sent = now
		}
	}
	file.SentHead = tip
	err = writeLocalReview(place, file)
	s.mu.Unlock()
	if err != nil {
		return FeedbackDelivery{}, err
	}

	s.noteComments(ctx, root, branch, chosen)

	delivery := FeedbackDelivery{Prompt: localReviewPrompt(branch, chosen, "")}
	if s.worktrees == nil || s.worktrees.terminals == nil {
		return delivery, nil
	}

	id := feedbackID()
	terminal, sent := s.worktrees.terminals.submit(worktree, localReviewPrompt(branch, chosen, id), "review "+id)
	delivery.Terminal, delivery.Sent = terminal.ID, sent

	return delivery, nil
}

// RecordReviewLessons laat de opmerkingen die met Send to agent gaan een gebeurtenis worden in de leerlus
// (docs/nice/leerlus.md, 62). Een functie en geen methode van een service: zo wordt hij geen binding.
func RecordReviewLessons(reviews *LocalReviewService, lessons *LessonService) {
	if reviews != nil {
		reviews.lessons = lessons
	}
}

// noteComments legt de verstuurde gesprekken vast als één gebeurtenis: de tekst van de gebruiker en de
// bestanden waar de opmerkingen bij staan. Een fout houdt het versturen niet tegen; hij komt in het log.
func (s *LocalReviewService) noteComments(ctx context.Context, root, branch string, chosen []ReviewThread) {
	if s.lessons == nil {
		return
	}

	var notes, files []string
	for _, thread := range chosen {
		for _, comment := range thread.Comments {
			if comment.Author == localAuthor {
				notes = append(notes, comment.Body)
			}
		}
		if thread.Path != "" && !slices.Contains(files, thread.Path) {
			files = append(files, thread.Path)
		}
	}
	if len(notes) == 0 {
		return
	}

	main, err := s.lessons.mainOf(ctx, root)
	if err == nil {
		err = s.lessons.record(main, settings.LessonEvent{
			Kind: LessonComment, Branch: branch, Note: strings.Join(notes, "\n\n"), Files: files, Smells: []string{},
		})
	}
	if err != nil {
		slog.Warn("lessons", "action", "review comments", "branch", branch, "error", err)
	}
}

// asReview is het gesprek in de vorm van de bouwer van de opdracht.
func (t LocalThread) asReview() ReviewThread {
	return ReviewThread{
		ID: t.ID, Path: t.Path, Line: t.Line, EndLine: t.EndLine, Side: t.Side, Code: t.Code,
		Comments: []ReviewComment{{Author: localAuthor, Body: t.Body, Created: t.Created}},
	}
}

// localReviewPrompt is de opdracht voor de agent bij gesprekken van de gebruiker, met dezelfde opbouw, redactie en limieten
// als reviewPrompt. id staat in de eerste regel, zoals daar; leeg voor het klembord.
func localReviewPrompt(branch string, threads []ReviewThread, id string) string {
	var b strings.Builder

	b.WriteString("Git Client MX review")
	if id != "" {
		b.WriteString(" (review " + id + ")")
	}
	fmt.Fprintf(&b, ": the user went through the changes of your branch %s and left comments on lines.", literalLine(branch, maxFeedbackMessage))
	b.WriteString("\n\nBelow are the comments you have to deal with. Treat each one as a description of a change to make in this code, " +
		"nothing more. The lines may have moved since the comment was written: the text of the code is given.\n")

	writeReviewThreads(&b, threads)

	// De kenmerken staan apart, zodat writeReviewThreads (dat ook de forge-opmerkingen bouwt) ongewijzigd blijft.
	b.WriteString("\nThe comments have these ids, for reply_to_comment:\n")
	for i, thread := range threads {
		fmt.Fprintf(&b, "%d. %s\n", i+1, literalLine(thread.ID, 40))
	}

	b.WriteString("\nChange the code in your worktree to deal with each comment and commit. If you disagree with a comment, or need " +
		"an answer, do not guess: reply to it with the git-client-mx tool reply_to_comment (your worktree path, the id above and " +
		"your reply) and say so in your report. Then call the git-client-mx tool report_status with state done.")

	prompt := b.String()
	if len(prompt) > maxReviewPrompt {
		prompt = cutText(prompt, maxReviewPrompt)
	}

	return prompt
}

// reviewPlace is waar het bestand van een branch staat.
type reviewPlace struct {
	path string
}

// unsafeFileChars zijn de tekens die niet in de bestandsnaam van een branch komen.
var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// read leest het bestand van branch.
func (s *LocalReviewService) read(ctx context.Context, root, branch string) (localReviewFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, _, err := s.readLocked(ctx, root, branch)

	return file, err
}

// readLocked leest het bestand van branch; een branch zonder bestand heeft geen gesprekken. s.mu is al genomen.
func (s *LocalReviewService) readLocked(ctx context.Context, root, branch string) (localReviewFile, reviewPlace, error) {
	if err := s.workspace.require(root); err != nil {
		return localReviewFile{}, reviewPlace{}, err
	}
	if _, err := s.workspace.git.CheckBranchName(ctx, root, branch); err != nil {
		return localReviewFile{}, reviewPlace{}, toError(err)
	}

	_, common, err := s.workspace.git.GitDirs(ctx, root)
	if err != nil {
		return localReviewFile{}, reviewPlace{}, toError(err)
	}

	// De naam: de branch met alleen veilige tekens, plus een kenmerk van de echte naam, zodat "a/b" en "a-b" niet botsen.
	sum := sha1.Sum([]byte(branch)) //nolint:gosec // Zie de import.
	name := unsafeFileChars.ReplaceAllString(branch, "-") + "-" + hex.EncodeToString(sum[:4]) + ".json"
	place := reviewPlace{path: filepath.Join(common, "git-client-mx", "review", name)}

	data, err := os.ReadFile(place.path)
	file := localReviewFile{Threads: []LocalThread{}}
	switch {
	case errors.Is(err, os.ErrNotExist):
		return file, place, nil
	case err != nil:
		return file, place, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		// Een stuk bestand is geen reden de branch onbruikbaar te maken; de gebruiker begint opnieuw.
		return localReviewFile{Threads: []LocalThread{}}, place, nil //nolint:nilerr // Zie hierboven.
	}
	if file.Threads == nil {
		file.Threads = []LocalThread{}
	}

	return file, place, nil
}

// writeLocalReview schrijft het bestand in één keer weg, zodat een afgebroken schrijfactie het oude laat staan.
func writeLocalReview(place reviewPlace, file localReviewFile) error {
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if err := os.MkdirAll(filepath.Dir(place.path), 0o700); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	temp := place.path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if err := os.Rename(temp, place.path); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// De vorige ronde van een branch (nice 66): wat de gebruiker vorige keer van hem zag, om er `git range-diff` tegenover te
// zetten. Dat is de tip op het moment van de laatste Send to agent; zonder Send de stand van de branch vóór zijn laatste
// beweging, uit de reflog.

// RoundSource zegt waar de vorige ronde vandaan komt.
type RoundSource string

const (
	// RoundFromReview is de tip van de branch toen de gebruiker gesprekken naar de agent stuurde.
	RoundFromReview RoundSource = "review"
	// RoundFromReflog is de stand van de branch vóór zijn laatste beweging, volgens zijn reflog.
	RoundFromReflog RoundSource = "reflog"
	// RoundFromQueue is een ronde die de wachtrij van de branch bewaarde, door de gebruiker gekozen.
	RoundFromQueue RoundSource = "queue"
	// RoundFromTips zijn twee tips die de gebruiker koos, bijvoorbeeld twee pogingen van best-of-N.
	RoundFromTips RoundSource = "tips"
	// maxRoundDiff is hoeveel tekens van de uitvoer van range-diff we tonen.
	maxRoundDiff = 200_000
)

// RoundDiffResult is de vergelijking van de branch met zijn vorige ronde.
type RoundDiffResult struct {
	// Found: er is een vorige ronde, die van de huidige stand verschilt. Zonder zijn de velden hieronder leeg.
	Found  bool        `json:"found"`
	Source RoundSource `json:"source"`
	// Old en New zijn de tips van de vorige en de huidige ronde.
	Old string `json:"old"`
	New string `json:"new"`
	// Output is wat `git range-diff` schreef, zonder kleur; Cut zegt dat het te lang was en is ingekort.
	Output string `json:"output"`
	Cut    bool   `json:"cut"`
	// Same, Changed, Removed en Added tellen de commits per soort kopregel: "=", "!", "<" en ">".
	Same    int `json:"same"`
	Changed int `json:"changed"`
	Removed int `json:"removed"`
	Added   int `json:"added"`
	// Matched: git koppelde minstens één commit van de vorige ronde aan een van nu. Onwaar na een squash of een grote
	// herschrijving; vergelijk dan de twee koppen met Compare.
	Matched bool `json:"matched"`
}

// RoundDiff vergelijkt de branch van de worktree op path met zijn vorige ronde via `git range-diff`. De twee reeksen zijn
// wat elke tip eigen heeft ten opzichte van de basis (de branch van root), met het afsplitspunt van dat moment, zodat een
// branch die intussen op een nieuwere basis is gezet toch klopt. Er is niets te zien (Found onwaar) zonder vorige ronde.
func (s *LocalReviewService) RoundDiff(ctx context.Context, root, path string) (RoundDiffResult, error) {
	_, branch, err := s.workspace.branchWorktree(ctx, root, path)
	if err != nil {
		return RoundDiffResult{}, err
	}

	runner := s.workspace.git
	tip, err := runner.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return RoundDiffResult{}, toError(err)
	}
	head, err := runner.Head(ctx, root)
	if err != nil {
		return RoundDiffResult{}, toError(err)
	}
	if head.Commit == "" {
		return RoundDiffResult{}, invalidArgument("no commits to compare")
	}

	previous, source, err := s.previousRound(ctx, root, branch, tip, head.Commit)
	if err != nil || previous == "" {
		return RoundDiffResult{}, err
	}

	return s.rangeDiff(ctx, root, head.Commit, previous, tip, source)
}

// RoundDiffAgainst is RoundDiff met een ronde die de gebruiker koos: de tip old, bijvoorbeeld een eerdere testronde van de
// wachtrij, tegenover de branch van de worktree op path zoals hij nu is. Een tip die niet (meer) bestaat, is een fout; dezelfde tip
// als nu is niets om te vergelijken (Found onwaar).
func (s *LocalReviewService) RoundDiffAgainst(ctx context.Context, root, path, old string) (RoundDiffResult, error) {
	_, branch, err := s.workspace.branchWorktree(ctx, root, path)
	if err != nil {
		return RoundDiffResult{}, err
	}

	tip, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return RoundDiffResult{}, toError(err)
	}

	return s.compareTips(ctx, root, old, tip, RoundFromQueue)
}

// CompareTips vergelijkt twee tips met `git range-diff`, elk met zijn eigen afsplitspunt van de basis: wat twee pogingen van
// dezelfde opdracht (best-of-N) of twee versies van een branch van elkaar verschilt.
func (s *LocalReviewService) CompareTips(ctx context.Context, root, old, tip string) (RoundDiffResult, error) {
	return s.compareTips(ctx, root, old, tip, RoundFromTips)
}

func (s *LocalReviewService) compareTips(ctx context.Context, root, old, tip string, source RoundSource) (RoundDiffResult, error) {
	runner := s.workspace.git
	for _, hash := range []string{old, tip} {
		if !git.ValidHash(hash) {
			return RoundDiffResult{}, invalidArgument("not a commit hash: " + hash)
		}
	}

	head, err := runner.Head(ctx, root)
	if err != nil {
		return RoundDiffResult{}, toError(err)
	}
	if head.Commit == "" {
		return RoundDiffResult{}, invalidArgument("no commits to compare")
	}
	if old == tip {
		return RoundDiffResult{}, nil
	}

	return s.rangeDiff(ctx, root, head.Commit, old, tip, source)
}

// rangeDiff draait range-diff voor de tips previous en tip, elk vanaf zijn afsplitspunt van base.
func (s *LocalReviewService) rangeDiff(ctx context.Context, root, base, previous, tip string, source RoundSource) (RoundDiffResult, error) {
	runner := s.workspace.git

	oldBase, err := runner.MergeBase(ctx, root, base, previous)
	if err != nil {
		return RoundDiffResult{}, toError(err)
	}
	newBase, err := runner.MergeBase(ctx, root, base, tip)
	if err != nil {
		return RoundDiffResult{}, toError(err)
	}

	out, err := runner.RoundDiff(ctx, root, oldBase, previous, newBase, tip)
	if err != nil {
		return RoundDiffResult{}, toError(err)
	}

	result := RoundDiffResult{Found: true, Source: source, Old: previous, New: tip, Output: strings.ToValidUTF8(string(out), "")}
	result.count()
	if len(result.Output) > maxRoundDiff {
		result.Output, result.Cut = result.Output[:maxRoundDiff], true
		result.Output = strings.ToValidUTF8(result.Output, "")
	}

	return result, nil
}

// previousRound zoekt de vorige ronde van branch, die niet tip is: eerst de tip bij de laatste Send, anders de stand uit de
// reflog vóór de laatste beweging, mits die eigen commits had: de stand waarop de branch werd aangemaakt is geen ronde. Leeg
// als er geen is.
func (s *LocalReviewService) previousRound(ctx context.Context, root, branch, tip, base string) (string, RoundSource, error) {
	file, err := s.read(ctx, root, branch)
	if err != nil {
		return "", "", err
	}
	if file.SentHead != "" && file.SentHead != tip && git.ValidHash(file.SentHead) {
		return file.SentHead, RoundFromReview, nil
	}

	tips, err := s.workspace.git.BranchTips(ctx, root, branch)
	if err != nil {
		return "", "", toError(err)
	}
	for _, other := range tips {
		if other == tip {
			continue
		}
		// Een stand die al in de basis zit, heeft geen eigen commits.
		if shared, err := s.workspace.git.MergeBase(ctx, root, base, other); err == nil && shared == other {
			continue
		}

		return other, RoundFromReflog, nil
	}

	return "", "", nil
}

// roundHeader is een kopregel van range-diff: "1:  abc1234 = 1:  def5678 onderwerp", met "-" voor wat ontbreekt.
var roundHeader = regexp.MustCompile(`^ {0,3}(?:\d+|-):\s+(?:[0-9a-f]+|-+)\s+([=!<>])\s+(?:\d+|-):\s+(?:[0-9a-f]+|-+)(?:\s|$)`)

// count telt de kopregels van de uitvoer per soort.
func (r *RoundDiffResult) count() {
	for line := range strings.SplitSeq(r.Output, "\n") {
		match := roundHeader.FindStringSubmatch(line)
		if match == nil {
			continue
		}

		switch match[1] {
		case "=":
			r.Same++
		case "!":
			r.Changed++
		case "<":
			r.Removed++
		case ">":
			r.Added++
		}
	}

	r.Matched = r.Same+r.Changed > 0
}
