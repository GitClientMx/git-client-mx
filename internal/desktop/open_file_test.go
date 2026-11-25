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

func TestSafeToOpenWithSystemOnlyAllowsText(t *testing.T) {
	t.Parallel()

	for file, want := range map[string]bool{
		`C:\r\notes.txt`:   true,
		`C:\r\README.MD`:   true,
		`/tmp/a/main.go`:   true,
		`C:\r\Makefile`:    true,
		`C:\r\.gitignore`:  true,
		`C:\r\build.bat`:   false,
		`C:\r\x.LNK`:       false,
		`C:\r\a.exe`:       false,
		`C:\r\a.hta`:       false,
		`C:\r\a.js`:        false,
		`C:\r\a.vbs`:       false,
		`C:\r\a.cmd`:       false,
		`C:\r\a.bat.`:      false,
		`C:\r\a.bat` + " ": false,
		`C:\r\a.txt:x.bat`: false,
		`C:\r\a.unknown`:   false,
		`C:\r\a.py`:        false,
		`C:\r\a.rb`:        false,
		`C:\r\a.php`:       false,
		`C:\r\a.html`:      false,
		`C:\r\a.HTM`:       false,
		`C:\r\a.svg`:       false,
		`C:\r\a.csv`:       false,
		`C:\r\a.tsv`:       false,
		`C:\r\a.sql`:       false,
		`C:\r\a.vue`:       false,
		`C:\r\a.mjs`:       false,
		`C:\r\a.cjs`:       false,
	} {
		if got := SafeToOpenWithSystem(file); got != want {
			t.Errorf("SafeToOpenWithSystem(%q) = %v, want %v", file, got, want)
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
