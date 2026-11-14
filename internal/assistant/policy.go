package assistant

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Class is wat een git-commando met de repository doet.
type Class string

// De klassen, van onschuldig tot gevaarlijk.
const (
	// ClassRead leest alleen; mag altijd.
	ClassRead Class = "read"
	// ClassChange verandert de repository, maar het herstelpunt zet het terug. Mag als het in het
	// goedgekeurde plan staat.
	ClassChange Class = "change"
	// ClassDanger gaat naar buiten (push) of is niet terug te zetten (niet-gevolgde bestanden
	// weggooien, een branch met eigen commits verwijderen): vraagt elke keer opnieuw.
	ClassDanger Class = "danger"
)

// Verdict is het oordeel over een commando.
type Verdict struct {
	Class Class
	// Reason zegt bij ClassDanger wat er gebeurt, voor de vraag aan de gebruiker.
	Reason string
}

const (
	maxArgs   = 60
	maxArgLen = 2000
)

// readOnly zijn subcommando's die alleen lezen, met welke argumenten ook.
var readOnly = []string{
	"status", "log", "show", "diff", "rev-parse", "rev-list", "ls-files", "ls-tree", "cat-file", "merge-base",
	"describe", "shortlog", "blame", "for-each-ref", "name-rev", "count-objects", "check-ignore", "check-attr",
	"grep", "whatchanged", "version", "cherry", "range-diff", "show-ref", "var",
}

// changing zijn subcommando's die de repository veranderen, terug te zetten met het herstelpunt.
var changing = []string{
	"add", "rm", "mv", "restore", "reset", "checkout", "switch", "commit", "merge", "rebase", "cherry-pick",
	"revert", "fetch", "pull",
}

// forbiddenAnywhere zijn opties die bij geen enkel commando mogen: ze starten andere programma's,
// schrijven buiten de repository, lezen buiten de repository, of slaan hooks over.
var forbiddenAnywhere = []string{
	"--exec", "--upload-pack", "--receive-pack", "--config", "--output", "--git-dir", "--work-tree",
	"--namespace", "--no-index", "--no-verify", "--ext-diff", "--edit-todo", "--mirror",
}

// interactive zijn subcommando's waar -i, -p, --interactive en --patch om antwoorden vragen; daar is
// niemand om te antwoorden. Bij log, show en diff is -p gewoon de diff tonen.
var interactive = []string{"add", "checkout", "reset", "restore", "stash", "commit", "clean", "rebase"}

// Check zegt wat args doet (args begint met het subcommando, zonder "git"), of waarom het niet mag.
// De fout is Engels: hij gaat naar Claude.
func Check(args []string) (Verdict, error) {
	if len(args) == 0 {
		return Verdict{}, errors.New("give the git subcommand and its arguments, without \"git\"")
	}
	if len(args) > maxArgs {
		return Verdict{}, fmt.Errorf("at most %d arguments", maxArgs)
	}
	for _, arg := range args {
		if len(arg) > maxArgLen || strings.ContainsAny(arg, "\x00\n\r") {
			return Verdict{}, fmt.Errorf("an argument is too long or contains a line break: %q", cut(arg, 80))
		}
		for _, option := range forbiddenAnywhere {
			// Ook varianten als --config-env en --exec-path.
			if strings.HasPrefix(arg, option) {
				return Verdict{}, fmt.Errorf("the option %s is not allowed here", option)
			}
		}
	}

	sub, rest := args[0], args[1:]
	if strings.HasPrefix(sub, "-") {
		return Verdict{}, errors.New("start with the subcommand; global options such as -c or -C are not allowed")
	}
	if slices.Contains(interactive, sub) && hasAny(rest, "-i", "-p", "--interactive", "--patch") {
		return Verdict{}, errors.New("interactive options (-i, -p, --interactive, --patch) are not possible: nobody can answer git's questions")
	}

	switch {
	case slices.Contains(readOnly, sub):
		return Verdict{Class: ClassRead}, nil
	case sub == "commit" && hasAny(rest, "-n"):
		return Verdict{}, errors.New("commit -n skips the hooks; that is not allowed")
	case sub == "rebase" && hasAny(rest, "-x"):
		return Verdict{}, errors.New("rebase -x runs commands; that is not allowed")
	case slices.Contains(changing, sub):
		return Verdict{Class: ClassChange}, nil
	}

	switch sub {
	case "branch":
		return checkBranch(rest)
	case "tag":
		return checkTag(rest)
	case "stash":
		return checkStash(rest)
	case "config":
		return checkConfig(rest)
	case "remote":
		return checkRemote(rest)
	case "reflog":
		if len(rest) == 0 || rest[0] == "show" || strings.HasPrefix(rest[0], "-") || !slices.Contains([]string{"expire", "delete", "drop"}, rest[0]) {
			return Verdict{Class: ClassRead}, nil
		}

		return Verdict{}, errors.New("changing the reflog is not allowed: it is how lost work is found again")
	case "submodule":
		if len(rest) == 0 || rest[0] == "status" || rest[0] == "summary" {
			return Verdict{Class: ClassRead}, nil
		}

		return Verdict{}, errors.New("only submodule status and summary are allowed")
	case "clean":
		if hasAny(rest, "-n", "--dry-run") {
			return Verdict{Class: ClassRead}, nil
		}

		return Verdict{Class: ClassDanger, Reason: "Gooit niet-gevolgde bestanden weg; die zijn niet terug te halen."}, nil
	case "push":
		reason := "Pusht naar de remote; dat is niet met het herstelpunt terug te draaien."
		if hasAny(rest, "-f", "--force", "--force-with-lease", "--force-if-includes") || anyPrefix(rest, "+", "--force-with-lease=") {
			reason = "Pusht geforceerd naar de remote: commits daar kunnen verdwijnen."
		}
		if hasAny(rest, "-d", "--delete") || anyPrefix(rest, ":") {
			reason = "Verwijdert iets op de remote."
		}

		return Verdict{Class: ClassDanger, Reason: reason}, nil
	}

	return Verdict{}, fmt.Errorf("git %s is not on the list of allowed subcommands", sub)
}

func checkBranch(rest []string) (Verdict, error) {
	switch {
	case hasAny(rest, "-D", "-f", "--force") || (hasAny(rest, "-d", "--delete") && hasAny(rest, "-f", "--force")):
		return Verdict{Class: ClassDanger, Reason: "Verwijdert of overschrijft een branch, ook als zijn commits nergens anders staan."}, nil
	case hasAny(rest, "-d", "--delete", "-m", "--move", "-M", "-c", "--copy", "-C", "-u", "--unset-upstream") || anyPrefix(rest, "--set-upstream-to"):
		return Verdict{Class: ClassChange}, nil
	case len(positional(rest)) == 0 || hasAny(rest, "-l", "--list", "-a", "--all", "-r", "--remotes", "--show-current") ||
		anyPrefix(rest, "--contains", "--merged", "--no-merged", "--points-at", "--format", "--sort"):
		return Verdict{Class: ClassRead}, nil
	default:
		// Een nieuwe branch.
		return Verdict{Class: ClassChange}, nil
	}
}

func checkTag(rest []string) (Verdict, error) {
	switch {
	case hasAny(rest, "-d", "--delete", "-f", "--force"):
		return Verdict{Class: ClassDanger, Reason: "Verwijdert of verplaatst een tag."}, nil
	case len(positional(rest)) == 0 || hasAny(rest, "-l", "--list") || anyPrefix(rest, "-n", "--contains", "--points-at", "--merged", "--sort", "--format"):
		return Verdict{Class: ClassRead}, nil
	default:
		return Verdict{Class: ClassChange}, nil
	}
}

func checkStash(rest []string) (Verdict, error) {
	if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
		// `git stash` en `git stash -u` zijn push.
		return Verdict{Class: ClassChange}, nil
	}

	switch rest[0] {
	case "list", "show":
		return Verdict{Class: ClassRead}, nil
	case "push", "save", "pop", "apply", "branch":
		return Verdict{Class: ClassChange}, nil
	case "drop", "clear":
		return Verdict{Class: ClassDanger, Reason: "Gooit opgeborgen wijzigingen (stash) weg."}, nil
	default:
		return Verdict{}, fmt.Errorf("git stash %s is not allowed", rest[0])
	}
}

func checkConfig(rest []string) (Verdict, error) {
	if hasAny(rest, "--add", "--unset", "--unset-all", "--replace-all", "--rename-section", "--remove-section", "--edit", "-e") {
		return Verdict{}, errors.New("changing the git config is not allowed")
	}
	if len(rest) > 0 && (rest[0] == "get" || rest[0] == "list") {
		return Verdict{Class: ClassRead}, nil
	}
	if hasAny(rest, "--list", "-l") || anyPrefix(rest, "--get") {
		return Verdict{Class: ClassRead}, nil
	}

	return Verdict{}, errors.New("only reading the config is allowed (config --get, --list)")
}

func checkRemote(rest []string) (Verdict, error) {
	if len(rest) == 0 || hasAny(rest, "-v", "--verbose") && len(rest) == 1 {
		return Verdict{Class: ClassRead}, nil
	}
	if rest[0] == "show" || rest[0] == "get-url" {
		return Verdict{Class: ClassRead}, nil
	}

	return Verdict{}, errors.New("only reading remotes is allowed (remote -v, remote show, remote get-url)")
}

func hasAny(args []string, options ...string) bool {
	return slices.ContainsFunc(args, func(arg string) bool { return slices.Contains(options, arg) })
}

func anyPrefix(args []string, prefixes ...string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(arg, prefix) })
	})
}

// positional zijn de argumenten die geen optie zijn.
func positional(args []string) []string {
	var list []string
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			list = append(list, arg)
		}
	}

	return list
}

// cut kort tekst in tot hooguit size tekens, zonder een teken door te knippen.
func cut(text string, size int) string {
	runes := []rune(text)
	if len(runes) <= size {
		return text
	}

	return string(runes[:size])
}
