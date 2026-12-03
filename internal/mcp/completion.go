package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
)

// Aanvullen van argumenten (completion/complete): een client die dat kan, stelt bij het typen van een argument van een prompt of een
// template voor resources waarden voor, zoals de hashes van recente commits of de namen van branches en tags.
//
// Uitgangspunten, zoals bij prompts en resources:
//   - Geen nieuw pad naar de repository. De kandidaten komen uit dezelfde leestools als altijd (get_log, get_status, list_branches), via
//     Toolset.Call: dezelfde controles, dezelfde grenzen.
//   - Wat de gebruiker typt, gaat nooit naar git of naar een tool. Het wordt alleen lokaal gebruikt om de kandidaten te filteren.
//   - Een kandidaat die de prompt zelf zou weigeren (checkRef, checkPath, een hash die geen hash is), wordt niet voorgesteld.
//   - Alleen voorstellen, geen gegevens: hashes, namen en paden, geen commitberichten of bestandsinhoud.

const (
	// maxCompletions is hoeveel waarden één antwoord hoogstens heeft; de specificatie staat er niet meer toe. total en hasMore zeggen of er meer waren.
	maxCompletions = 100
	// completionCommits is hoeveel recente commits meedoen als kandidaat.
	completionCommits = 100
	// completionHashLen is de lengte van een hash zoals de aanvulling hem voorstelt.
	completionHashLen = 12
)

// completer zegt waar de waarden voor één argument vandaan komen.
type completer struct {
	// kind is "prompt" of "resource"; ref de naam van de prompt of de URI van het template.
	kind, ref, argument string
	// candidates geeft alle mogelijke waarden, in de volgorde waarin ze voorgesteld worden.
	candidates func(ctx context.Context, p *Protocol, client string) []string
	// matches zegt of kandidaat past bij wat de gebruiker typte.
	matches func(candidate, typed string) bool
}

var completers = []completer{
	{kind: "prompt", ref: "explain_commit", argument: "hash", candidates: commitCandidates, matches: hashMatches},
	{kind: "resource", ref: "gitmx://commit/{hash}", argument: "hash", candidates: commitCandidates, matches: hashMatches},
	{kind: "prompt", ref: "resolve_conflict", argument: "path", candidates: conflictCandidates, matches: foldedPrefix},
	{kind: "prompt", ref: "changelog", argument: "from", candidates: refCandidates, matches: foldedPrefix},
	{kind: "prompt", ref: "changelog", argument: "to", candidates: refCandidates, matches: foldedPrefix},
	{kind: "prompt", ref: "prepare_pr", argument: "base", candidates: refCandidates, matches: foldedPrefix},
}

// hashMatches: de getypte waarde is het begin van de hash, zonder letten op hoofdletters; alleen hexadecimale tekens kunnen passen.
func hashMatches(candidate, typed string) bool {
	return strings.HasPrefix(candidate, strings.ToLower(typed))
}

// foldedPrefix: de getypte waarde is het begin van de kandidaat, zonder letten op hoofdletters.
func foldedPrefix(candidate, typed string) bool {
	return strings.HasPrefix(strings.ToLower(candidate), strings.ToLower(typed))
}

// readTool roept een leestool aan en leest zijn JSON; false bij een fout (geen repository open, bijvoorbeeld): aanvullen is bijzaak en
// geeft dan geen waarden in plaats van een fout.
func (p *Protocol) readTool(ctx context.Context, client, tool, args string, into any) bool {
	text, isError := p.tools.Call(ctx, client, tool, json.RawMessage(args))
	if isError {
		return false
	}

	return json.Unmarshal([]byte(text), into) == nil
}

// commitCandidates zijn de hashes van de recente commits van HEAD, ingekort.
func commitCandidates(ctx context.Context, p *Protocol, client string) []string {
	var log logResult
	if !p.readTool(ctx, client, "get_log", fmt.Sprintf(`{"limit":%d}`, completionCommits), &log) {
		return nil
	}

	hashes := make([]string, 0, len(log.Commits))
	for _, commit := range log.Commits {
		if git.ValidHash(commit.Hash) {
			hashes = append(hashes, commit.Hash[:min(len(commit.Hash), completionHashLen)])
		}
	}

	return hashes
}

// conflictCandidates zijn de paden met een merge-conflict.
func conflictCandidates(ctx context.Context, p *Protocol, client string) []string {
	var status statusResult
	if !p.readTool(ctx, client, "get_status", `{}`, &status) {
		return nil
	}

	paths := make([]string, 0, len(status.Conflicted))
	for _, file := range status.Conflicted {
		if checkPath(file.Path) == nil {
			paths = append(paths, file.Path)
		}
	}

	return paths
}

// refCandidates zijn de lokale branches, de tags en de remote branches, in die volgorde.
func refCandidates(ctx context.Context, p *Protocol, client string) []string {
	var branches branchesResult
	if !p.readTool(ctx, client, "list_branches", `{}`, &branches) {
		return nil
	}

	var names []string
	for _, branch := range branches.Local {
		names = append(names, branch.Name)
	}
	names = append(names, branches.Tags...)
	names = append(names, branches.Remote...)

	valid := names[:0]
	for _, name := range names {
		if checkRef(name) == nil {
			valid = append(valid, name)
		}
	}

	return valid
}

// complete beantwoordt completion/complete. Het komt in de activiteit als "completion <soort> <naam>.<argument>", zonder de getypte waarde, en
// telt mee voor maxInFlight.
func (p *Protocol) complete(ctx context.Context, id, params json.RawMessage, client string) []byte {
	var given struct {
		Ref struct {
			Type string `json:"type"`
			Name string `json:"name"`
			URI  string `json:"uri"`
		} `json:"ref"`
		Argument struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"argument"`
	}
	if err := json.Unmarshal(params, &given); err != nil || given.Argument.Name == "" {
		return errorBody(id, codeInvalidParams, "Invalid params: expected a ref and an argument with a name and a value.")
	}

	typed := given.Argument.Value
	if len(typed) > maxPromptArg || strings.ContainsFunc(typed, unicode.IsControl) {
		return errorBody(id, codeInvalidParams, fmt.Sprintf("Invalid argument value: at most %d characters, on one line.", maxPromptArg))
	}

	var kind, ref string
	switch given.Ref.Type {
	case "ref/prompt":
		kind, ref = "prompt", given.Ref.Name
		item, found := p.findPrompt(ref)
		if !found {
			return errorBody(id, codeInvalidParams, "Unknown prompt: "+textutil.Cut(ref, 100))
		}
		if !hasArgument(item, given.Argument.Name) {
			return errorBody(id, codeInvalidParams, "Unknown argument: "+textutil.Cut(given.Argument.Name, 100))
		}
	case "ref/resource":
		kind, ref = "resource", given.Ref.URI
		if !p.hasResourceTemplate(ref) {
			return errorBody(id, codeInvalidParams, "Unknown resource template: "+textutil.Cut(ref, 100))
		}
	default:
		return errorBody(id, codeInvalidParams, "Invalid params: ref.type must be ref/prompt or ref/resource.")
	}

	found := -1
	for i, item := range completers {
		if item.kind == kind && item.ref == ref && item.argument == given.Argument.Name {
			found = i
		}
	}
	if found < 0 {
		// Een argument waar niets voor aan te vullen valt (een vrije tekst).
		return resultBody(id, completionBody(nil))
	}

	p.mu.Lock()
	busy := p.inFlight >= maxInFlight
	if !busy {
		p.inFlight++
	}
	p.mu.Unlock()

	if busy {
		return errorBody(id, codeInternal, "Too many calls at once; try again in a moment.")
	}
	defer func() {
		p.mu.Lock()
		p.inFlight--
		p.mu.Unlock()
	}()

	started := p.now()
	source := completers[found]
	var matching []string
	for _, candidate := range source.candidates(ctx, p, client) {
		if source.matches(candidate, typed) {
			matching = append(matching, candidate)
		}
	}
	if p.onCall != nil {
		p.onCall(CallInfo{Tool: fmt.Sprintf("completion %s %s.%s", kind, textutil.Cut(ref, 100), source.argument), Client: client, Took: p.now().Sub(started)})
	}

	return resultBody(id, completionBody(matching))
}

// completionBody is het antwoord: hoogstens maxCompletions waarden, met het totaal en of er meer waren.
func completionBody(values []string) map[string]any {
	total := len(values)
	if len(values) > maxCompletions {
		values = values[:maxCompletions]
	}
	if values == nil {
		values = []string{}
	}

	return map[string]any{"completion": map[string]any{"values": values, "total": total, "hasMore": total > len(values)}}
}

// findPrompt zoekt een prompt die er is (alle tools waar hij naar verwijst zijn er).
func (p *Protocol) findPrompt(name string) (prompt, bool) {
	for _, item := range prompts {
		if item.Name == name && item.available(p.tools) {
			return item, true
		}
	}

	return prompt{}, false
}

func hasArgument(item prompt, name string) bool {
	for _, arg := range item.Args {
		if arg.Name == name {
			return true
		}
	}

	return false
}

// hasResourceTemplate zegt of uri een template is dat er is, zoals resources/templates/list het geeft.
func (p *Protocol) hasResourceTemplate(uri string) bool {
	for _, item := range resourceTemplates {
		if item.URITemplate == uri && item.available(p.tools) {
			return true
		}
	}

	return false
}
