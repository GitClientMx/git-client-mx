package assistant

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckTasks(t *testing.T) {
	t.Parallel()

	proposal, err := checkTasks("```json\n" + `{"tasks":[{"title":" Add\nit ","task":"Do it"},{"title":"b","task":"c","files":["../x"],"after":[7]}]}` + "\n```")
	if err != nil || len(proposal.Tasks) != 2 || proposal.Tasks[0].Title != "Add it" || proposal.Tasks[0].Files == nil || proposal.Tasks[0].After == nil {
		t.Fatalf("proposal = %+v, %v", proposal, err)
	}

	task := `{"title":"a","task":"b"}`
	for name, answer := range map[string]string{
		"no json":        "sorry",
		"no tasks":       `{"tasks":[]}`,
		"too many":       `{"tasks":[` + strings.Repeat(task+",", 12) + task + `]}`,
		"no title":       `{"tasks":[{"task":"b"}]}`,
		"long task":      `{"tasks":[{"title":"a","task":"` + strings.Repeat("x", maxPlannedText+1) + `"}]}`,
		"control":        `{"tasks":[{"title":"a","task":"b\u001b[2J"}]}`,
		"too many files": `{"tasks":[{"title":"a","task":"b","files":[` + strings.Repeat(`"f",`, 20) + `"f"]}]}`,
		"long path":      `{"tasks":[{"title":"a","task":"b","files":["` + strings.Repeat("p", 201) + `"]}]}`,
	} {
		if _, err := checkTasks(answer); !errors.Is(err, ErrInvalidTasks) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFileList(t *testing.T) {
	t.Parallel()

	if got := fileList([]string{"a.go", "dir/b.go", "bad\nname"}); got != "Files in the repository:\na.go\ndir/b.go" {
		t.Errorf("list = %q", got)
	}

	var many []string
	for range 3000 {
		many = append(many, "some/rather/long/folder/name.go")
	}
	if got := fileList(many); got != "Folders in the repository (too many files to list):\nsome/rather/long/folder/" {
		t.Errorf("folders = %q", got)
	}
	if got := fileList(nil); got != "" {
		t.Errorf("empty = %q", got)
	}
}
