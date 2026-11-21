package desktop

import (
	"errors"
	"reflect"
	"testing"
)

func TestSplitCommandKeepsQuotedPartsTogether(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		line string
		want []string
	}{
		{`code`, []string{"code"}},
		{`code --reuse-window`, []string{"code", "--reuse-window"}},
		{`  code   -g  `, []string{"code", "-g"}},
		{`"C:\Program Files\Code\Code.exe" --reuse-window`, []string{`C:\Program Files\Code\Code.exe`, "--reuse-window"}},
		{`notepad++ & calc`, []string{"notepad++", "&", "calc"}},
		{`code ""`, []string{"code", ""}},
	} {
		got, err := SplitCommand(test.line)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("SplitCommand(%q) = %q, %v, want %q", test.line, got, err, test.want)
		}
	}
}

func TestSplitCommandRefusesAnEmptyOrUnclosedCommand(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"", "   ", `"C:\Program Files\Code`} {
		if _, err := SplitCommand(line); !errors.Is(err, ErrEditorCommand) {
			t.Errorf("SplitCommand(%q) err = %v, want ErrEditorCommand", line, err)
		}
	}
}
