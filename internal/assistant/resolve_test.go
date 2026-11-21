package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const conflicted = "begin\n<<<<<<< main\nnaam = een\n||||||| basis\nnaam = oud\n=======\nnaam = twee\n>>>>>>> feature\nmidden\n<<<<<<< main\nx\n=======\ny\n>>>>>>> feature\neinde\n"

func TestParseResolution(t *testing.T) {
	good := `{"blocks":[{"text":"naam = twee\n","explanation":" feature is nieuwer "},{"text":"","explanation":"Allebei weg."}]}`

	blocks, err := parseResolution("```json\n"+good+"\n```", 2)
	if err != nil {
		t.Fatal(err)
	}
	if blocks[0].Text != "naam = twee\n" || blocks[0].Explanation != "feature is nieuwer" || blocks[1].Text != "" {
		t.Errorf("blocks = %+v", blocks)
	}

	for _, bad := range []string{
		`{"blocks":[{"text":"a\n","explanation":"x"}]}`,
		`{"blocks":[{"text":"<<<<<<< main\na\n","explanation":"x"},{"text":"b","explanation":"y"}]}`,
		`geen json`,
	} {
		if _, err := parseResolution(bad, 2); err == nil {
			t.Errorf("parseResolution(%q) = nil error", bad)
		}
	}

	if got := countConflicts(conflicted); got != 2 {
		t.Errorf("countConflicts = %d", got)
	}
}

func TestSuggestResolution(t *testing.T) {
	answer := `{"blocks":[{"text":"naam = twee\n","explanation":"De kant van feature."},{"text":"x\ny\n","explanation":"Allebei."}]}`

	var body map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		textReply(answer)(w, r)
	}))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}
	ctx := context.Background()

	if _, err := SuggestResolution(ctx, "a.ini", "geen conflicten\n", "main", "feature", ResolveIntents{}, DefaultModel, testKey, client...); !errors.Is(err, ErrNoConflicts) {
		t.Errorf("without conflicts: %v", err)
	}

	blocks, err := SuggestResolution(ctx, "a.ini", conflicted, "main", "feature", ResolveIntents{}, DefaultModel, testKey, client...)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 2 || blocks[1].Text != "x\ny\n" {
		t.Errorf("blocks = %+v", blocks)
	}

	content := fmt.Sprint(body["messages"])
	if !strings.Contains(content, "Conflict blocks: 2") || !strings.Contains(content, "naam = oud") || !strings.Contains(content, "File: a.ini") {
		t.Errorf("request = %s", content)
	}
	if fmt.Sprint(body["thinking"]) != "map[type:adaptive]" {
		t.Errorf("thinking = %v", body["thinking"])
	}
}
