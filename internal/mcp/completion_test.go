package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// stubTools is een Toolset met vaste antwoorden, voor wat een echte repository lastig maakt. Het onthoudt wat er gevraagd werd.
type stubTools struct {
	mu      sync.Mutex
	replies map[string]string
	fail    bool
	asked   []string
}

func (s *stubTools) List() []Tool { return nil }

func (s *stubTools) Has(string) bool { return true }

func (s *stubTools) Call(_ context.Context, _, name string, args json.RawMessage) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.asked = append(s.asked, name+" "+string(args))
	if s.fail {
		return "No repository is open in Git Client MX.", true
	}

	reply, ok := s.replies[name]

	return reply, !ok
}

// completion is het antwoord op een completion/complete: de waarden, of de foutcode.
type completion struct {
	Values  []string
	Total   int
	HasMore bool
	Code    int
}

func complete(t *testing.T, p *Protocol, params string) completion {
	t.Helper()

	reply := handle(t, p, `{"jsonrpc":"2.0","id":1,"method":"completion/complete","params":`+params+`}`)
	if failure, ok := reply["error"].(map[string]any); ok {
		code, _ := failure["code"].(float64)

		return completion{Code: int(code)}
	}

	result, _ := reply["result"].(map[string]any)
	body, _ := result["completion"].(map[string]any)
	if body == nil {
		t.Fatalf("completion/complete = %v", reply)
	}

	values := []string{}
	for _, value := range body["values"].([]any) {
		values = append(values, value.(string))
	}
	total, _ := body["total"].(float64)
	more, _ := body["hasMore"].(bool)

	return completion{Values: values, Total: int(total), HasMore: more}
}

func promptRef(name, argument, value string) string {
	return fmt.Sprintf(`{"ref":{"type":"ref/prompt","name":%q},"argument":{"name":%q,"value":%q}}`, name, argument, value)
}

func TestInitializeAnnouncesCompletions(t *testing.T) {
	t.Parallel()

	protocol := NewProtocol(newRepo(t).tools, "test", nil)

	result, _ := handle(t, protocol, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)["result"].(map[string]any)
	capabilities, _ := result["capabilities"].(map[string]any)
	if capabilities["completions"] == nil {
		t.Errorf("capabilities = %v", capabilities)
	}
}

func TestCompleteCommitsAndRefs(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.git("tag", "v1.0")
	r.git("branch", "feature/x")
	protocol := NewProtocol(r.tools, "test", nil)
	head := r.git("rev-parse", "HEAD")

	all := complete(t, protocol, promptRef("explain_commit", "hash", ""))
	if len(all.Values) != 2 || all.Total != 2 || all.HasMore || len(all.Values[0]) != completionHashLen || !strings.HasPrefix(head, all.Values[0]) {
		t.Fatalf("hashes = %+v (HEAD %s)", all, head)
	}

	// Een begin van de hash, ook met hoofdletters; wat geen hexadecimaal is, past nergens.
	if got := complete(t, protocol, promptRef("explain_commit", "hash", strings.ToUpper(head[:6]))); len(got.Values) != 1 || got.Values[0] != head[:completionHashLen] {
		t.Errorf("prefix = %+v", got)
	}
	if got := complete(t, protocol, promptRef("explain_commit", "hash", "zz")); len(got.Values) != 0 {
		t.Errorf("geen hex = %+v", got)
	}

	// De resource-template voor een commit vult hetzelfde aan.
	template := fmt.Sprintf(`{"ref":{"type":"ref/resource","uri":"gitmx://commit/{hash}"},"argument":{"name":"hash","value":%q}}`, head[:5])
	if got := complete(t, protocol, template); len(got.Values) != 1 {
		t.Errorf("template = %+v", got)
	}

	// Branches vóór tags, en zonder letten op hoofdletters.
	refs := complete(t, protocol, promptRef("changelog", "from", ""))
	if strings.Join(refs.Values, ",") != "feature/x,main,v1.0" {
		t.Errorf("refs = %+v", refs)
	}
	if got := complete(t, protocol, promptRef("changelog", "to", "V")); strings.Join(got.Values, ",") != "v1.0" {
		t.Errorf("tag = %+v", got)
	}
	if got := complete(t, protocol, promptRef("prepare_pr", "base", "fe")); strings.Join(got.Values, ",") != "feature/x" {
		t.Errorf("base = %+v", got)
	}
}

func TestCompleteUsesOnlyValidCandidatesAndCapsTheList(t *testing.T) {
	t.Parallel()

	var commits []string
	for i := range 150 {
		commits = append(commits, fmt.Sprintf(`{"hash":"%040x"}`, i+1))
	}

	stub := &stubTools{replies: map[string]string{
		"get_status":    `{"conflicted":[{"path":"src/a.go"},{"path":"../evil.go"},{"path":"SRC/b.go"},{"path":"docs/c.md"},{"path":"-rf"}]}`,
		"get_log":       `{"commits":[` + strings.Join(commits, ",") + `]}`,
		"list_branches": `{"local":[{"name":"main"},{"name":"--output=x"},{"name":"a..b"}],"tags":["v1","bad name"],"remote":["origin/main"]}`,
	}}
	protocol := NewProtocol(stub, "test", nil)

	// Alleen paden die de prompt zelf accepteert, zonder letten op hoofdletters.
	if got := complete(t, protocol, promptRef("resolve_conflict", "path", "src/")); strings.Join(got.Values, ",") != "src/a.go,SRC/b.go" {
		t.Errorf("paden = %+v", got)
	}
	if got := complete(t, protocol, promptRef("resolve_conflict", "path", "")); strings.Join(got.Values, ",") != "src/a.go,SRC/b.go,docs/c.md" {
		t.Errorf("alle paden = %+v", got)
	}

	// Namen die checkRef weigert, worden niet voorgesteld.
	if got := complete(t, protocol, promptRef("changelog", "from", "")); strings.Join(got.Values, ",") != "main,v1,origin/main" {
		t.Errorf("refs = %+v", got)
	}

	// Meer dan 100 passende kandidaten: 100 waarden, het totaal en hasMore.
	many := complete(t, protocol, promptRef("explain_commit", "hash", "0"))
	if len(many.Values) != maxCompletions || many.Total != 150 || !many.HasMore {
		t.Errorf("veel hashes: %d waarden, total %d, hasMore %v", len(many.Values), many.Total, many.HasMore)
	}
}

func TestCompleteNeverPassesWhatIsTypedToATool(t *testing.T) {
	t.Parallel()

	stub := &stubTools{replies: map[string]string{
		"get_status":    `{"conflicted":[]}`,
		"get_log":       `{"commits":[]}`,
		"list_branches": `{"local":[],"tags":[],"remote":[]}`,
	}}
	var recorded []CallInfo
	protocol := NewProtocol(stub, "test", func(info CallInfo) { recorded = append(recorded, info) })

	const marker = "GETYPTE-WAARDE"
	for _, params := range []string{
		promptRef("explain_commit", "hash", marker),
		promptRef("resolve_conflict", "path", marker),
		promptRef("changelog", "from", marker),
		promptRef("review_staged", "focus", marker),
	} {
		complete(t, protocol, params)
	}

	for _, asked := range stub.asked {
		if strings.Contains(asked, marker) {
			t.Errorf("de getypte waarde kwam bij een tool: %s", asked)
		}
	}
	for _, info := range recorded {
		if strings.Contains(info.Tool, marker) || !strings.HasPrefix(info.Tool, "completion ") {
			t.Errorf("activiteit = %+v", info)
		}
	}

	// Een argument zonder aanvulling (vrije tekst) geeft niets terug en vraagt geen tool om iets.
	before := len(stub.asked)
	if got := complete(t, protocol, promptRef("review_staged", "focus", "err")); len(got.Values) != 0 || got.Code != 0 || len(stub.asked) != before {
		t.Errorf("focus = %+v, asked %d -> %d", got, before, len(stub.asked))
	}
}

func TestCompleteWithoutARepositoryGivesNoValues(t *testing.T) {
	t.Parallel()

	protocol := NewProtocol(&stubTools{fail: true}, "test", nil)

	if got := complete(t, protocol, promptRef("explain_commit", "hash", "")); got.Code != 0 || len(got.Values) != 0 {
		t.Errorf("zonder repository = %+v", got)
	}
}

func TestCompleteRefusesBadRequests(t *testing.T) {
	t.Parallel()

	protocol := NewProtocol(&stubTools{replies: map[string]string{}}, "test", nil)

	for name, params := range map[string]string{
		"geen parameters":       `{}`,
		"geen argument":         `{"ref":{"type":"ref/prompt","name":"explain_commit"}}`,
		"onbekende prompt":      promptRef("nietbestaand", "hash", ""),
		"onbekend argument":     promptRef("explain_commit", "path", ""),
		"onbekend soort":        `{"ref":{"type":"ref/tool","name":"get_status"},"argument":{"name":"x","value":""}}`,
		"onbekend template":     `{"ref":{"type":"ref/resource","uri":"gitmx://nergens/{x}"},"argument":{"name":"x","value":""}}`,
		"template zonder uri":   `{"ref":{"type":"ref/resource"},"argument":{"name":"hash","value":""}}`,
		"waarde te lang":        promptRef("explain_commit", "hash", strings.Repeat("a", maxPromptArg+1)),
		"waarde met regeleinde": promptRef("explain_commit", "hash", "ab\ncd"),
		"waarde geen tekst":     `{"ref":{"type":"ref/prompt","name":"explain_commit"},"argument":{"name":"hash","value":5}}`,
	} {
		if got := complete(t, protocol, params); got.Code != codeInvalidParams {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
