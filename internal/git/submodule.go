package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// SubmoduleState is hoe een submodule erbij staat, vergeleken met wat de bovenliggende
// repository vastlegt.
type SubmoduleState string

// De toestanden van een submodule.
const (
	// SubmoduleUninitialized: nog niet opgehaald of niet uitgecheckt; de map is leeg.
	SubmoduleUninitialized SubmoduleState = "uninitialized"
	// SubmoduleClean: op de vastgelegde commit, zonder eigen wijzigingen.
	SubmoduleClean SubmoduleState = "clean"
	// SubmoduleDifferent: op een andere commit dan vastgelegd (met of zonder eigen wijzigingen).
	SubmoduleDifferent SubmoduleState = "different"
	// SubmoduleModified: op de vastgelegde commit, maar met eigen wijzigingen of nieuwe bestanden.
	SubmoduleModified SubmoduleState = "modified"
	// SubmoduleConflict: de vastgelegde commit is een conflict van een merge of rebase.
	SubmoduleConflict SubmoduleState = "conflict"
	// SubmoduleMissing: staat in .gitmodules, maar niet als submodule in de index.
	SubmoduleMissing SubmoduleState = "missing"
)

// Submodule is één submodule op het eerste niveau: uit .gitmodules, de index en de werkmap.
type Submodule struct {
	// Name is de naam uit .gitmodules; vaak gelijk aan het pad.
	Name string
	// Path is relatief aan de root, met / als scheidingsteken.
	Path string
	// URL is het adres waar git hem vandaan haalt: na initialiseren uit .git/config, anders uit
	// .gitmodules. Ongefilterd; zie StripCredentials om te tonen.
	URL string
	// GitmodulesURL is het adres in .gitmodules als dat afwijkt van het adres in .git/config (URL):
	// iemand wijzigde het in .gitmodules en `git submodule sync` is nog niet gedraaid. Leeg als ze
	// gelijk zijn, als er nog geen adres in de config staat, en bij een relatief adres ("../lib.git"):
	// dat zet git bij het initialiseren om naar een volledig adres, en is niet goedkoop te vergelijken.
	GitmodulesURL string
	// Branch is submodule.<naam>.branch uit .gitmodules; leeg als die er niet staat.
	Branch string
	// Recorded is de commit die de bovenliggende repository in de index vastlegt; leeg bij missing
	// en conflict.
	Recorded string
	// Current is de commit die er in de werkmap staat; leeg als hij niet geïnitialiseerd is.
	Current string
	State   SubmoduleState
	// Modified: gevolgde bestanden in de submodule zijn veranderd. Untracked: er staan nieuwe
	// bestanden in.
	Modified  bool
	Untracked bool
	// Nested: de submodule heeft zelf submodules (een eigen .gitmodules).
	Nested bool
}

// Submodules geeft de submodules van de repository in root, op pad, uit .gitmodules in de
// werkmap. Alleen het eerste niveau; Nested zegt of er daaronder meer zijn. Zonder .gitmodules is
// de lijst leeg, zonder dat git draait.
func (r *Runner) Submodules(ctx context.Context, root string) ([]Submodule, error) {
	info, err := os.Lstat(filepath.Join(root, ".gitmodules"))
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		// Git leest een .gitmodules die een link is ook niet.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	modules, err := r.submoduleConfig(ctx, root, "--file", ".gitmodules")
	if err != nil || len(modules) == 0 {
		return nil, err
	}
	local, err := r.submoduleConfig(ctx, root)
	if err != nil {
		return nil, err
	}

	list := make([]Submodule, 0, len(modules))
	for name, values := range modules {
		p := strings.TrimSuffix(values["path"], "/")
		if !ValidSubmodulePath(p) {
			// Git weigert zo'n pad ook; het hoort niet in de lijst.
			continue
		}
		url := values["url"]
		changed := ""
		if configured := local[name]["url"]; configured != "" {
			if configured != url && url != "" && !relativeURL(url) {
				changed = url
			}
			url = configured
		}
		list = append(list, Submodule{Name: name, Path: p, URL: url, GitmodulesURL: changed, Branch: values["branch"]})
	}
	slices.SortFunc(list, func(a, b Submodule) int { return strings.Compare(a.Path, b.Path) })

	if err := r.addSubmoduleState(ctx, root, list); err != nil {
		return nil, err
	}

	return list, nil
}

// submoduleConfig leest submodule.<naam>.<sleutel> uit de config (met extra opties zoals --file),
// per naam. Een naam mag punten bevatten: de sleutel is wat na de laatste punt komt.
func (r *Runner) submoduleConfig(ctx context.Context, root string, options ...string) (map[string]map[string]string, error) {
	args := append([]string{"config"}, options...)
	out, err := r.Read(ctx, root, append(args, "--null", "--get-regexp", `^submodule\..*\.(path|url|branch)$`)...)
	if isExit(err, 1) {
		// Geen enkele sleutel.
		return map[string]map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}

	result := map[string]map[string]string{}
	for _, record := range strings.Split(string(out), "\x00") {
		key, value, _ := strings.Cut(record, "\n")
		rest, ok := strings.CutPrefix(key, "submodule.")
		dot := strings.LastIndexByte(rest, '.')
		if !ok || dot <= 0 {
			continue
		}
		name, field := rest[:dot], rest[dot+1:]
		if result[name] == nil {
			result[name] = map[string]string{}
		}
		result[name][field] = value
	}

	return result, nil
}

// ValidSubmodulePath zegt of p een pad binnen de werkmap is: relatief, zonder "..", en geen .git.
func ValidSubmodulePath(p string) bool {
	if p == "" || strings.ContainsRune(p, '\\') || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return false
		}
	}

	return !path.IsAbs(p) && filepath.IsLocal(filepath.FromSlash(p))
}

// addSubmoduleState vult de vastgelegde en de echte commit en de toestand in: de index (één
// ls-files), de werkmap (één status voor alle submodules) en voor een submodule op een andere
// commit diens HEAD.
func (r *Runner) addSubmoduleState(ctx context.Context, root string, list []Submodule) error {
	// Paden zijn voor de Runner altijd letterlijk (GIT_LITERAL_PATHSPECS).
	pathspecs := make([]string, len(list))
	for i, module := range list {
		pathspecs[i] = module.Path
	}

	recorded, conflicted, err := r.gitlinks(ctx, root, pathspecs)
	if err != nil {
		return err
	}

	// De vlaggen S<c><m><u> per submodule. --ignore-submodules=none: ook als de gebruiker of
	// .gitmodules (submodule.<naam>.ignore) ze verbergt.
	out, err := r.Read(ctx, root, append([]string{"status", "--porcelain=v2", "-z", "--ignore-submodules=none", "--untracked-files=no", "--"}, pathspecs...)...)
	if err != nil {
		return err
	}
	status, err := ParseStatus(out)
	if err != nil {
		return err
	}
	flags := map[string]FileStatus{}
	for _, file := range status.Files {
		flags[file.Path] = file
	}

	for i := range list {
		module := &list[i]
		module.Recorded = recorded[module.Path]
		dir := filepath.Join(root, filepath.FromSlash(module.Path))

		switch {
		case conflicted[module.Path]:
			module.State = SubmoduleConflict
			continue
		case module.Recorded == "":
			module.State = SubmoduleMissing
			continue
		case !populated(dir):
			module.State = SubmoduleUninitialized
			continue
		}

		file := flags[module.Path]
		module.Modified, module.Untracked = file.SubmoduleModified, file.SubmoduleUntracked
		module.Nested = regularFile(filepath.Join(dir, ".gitmodules"))
		module.Current = module.Recorded

		switch {
		case file.SubmoduleCommit:
			head, err := r.Read(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD")
			if err != nil {
				// Een .git die nergens meer naar wijst: niet bruikbaar, dus opnieuw ophalen.
				module.State, module.Current = SubmoduleUninitialized, ""
				continue
			}
			module.Current = strings.TrimSpace(string(head))
			module.State = SubmoduleDifferent
		case module.Modified || module.Untracked:
			module.State = SubmoduleModified
		default:
			module.State = SubmoduleClean
		}
	}

	return nil
}

// gitlinks leest de submodules (modus 160000) in de index op pathspecs: de commit per pad, en
// welke paden een conflict hebben.
func (r *Runner) gitlinks(ctx context.Context, root string, pathspecs []string) (map[string]string, map[string]bool, error) {
	out, err := r.Read(ctx, root, append([]string{"ls-files", "--stage", "-z", "--"}, pathspecs...)...)
	if err != nil {
		return nil, nil, err
	}

	commits, conflicted := map[string]string{}, map[string]bool{}
	for _, record := range strings.Split(string(out), "\x00") {
		// <modus> <hash> <stage>\t<pad>
		info, p, ok := strings.Cut(record, "\t")
		fields := strings.Fields(info)
		if !ok || len(fields) != 3 || fields[0] != "160000" {
			continue
		}
		if fields[2] != "0" {
			conflicted[p] = true

			continue
		}
		commits[p] = fields[1]
	}

	return commits, conflicted, nil
}

// populated zegt of de submodule in dir uitgecheckt is: er staat een .git (meestal een bestand
// dat naar .git/modules/<naam> wijst).
func populated(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))

	return err == nil
}

// Populated zegt of de submodule in dir uitgecheckt is.
func Populated(dir string) bool { return populated(dir) }

func regularFile(p string) bool {
	info, err := os.Lstat(p)

	return err == nil && info.Mode().IsRegular()
}

// noExtProtocol laat git nooit het protocol ext gebruiken, ook niet als de gebruiker
// protocol.allow=always heeft: met ext:: start git een willekeurig commando, en een URL in
// .gitmodules komt van wie de repository maakte. Via -c geldt het ook voor de git-processen die
// een submodule klonen. Zonder deze regel staat ext standaard ook al uit.
var noExtProtocol = []string{"-c", "protocol.ext.allow=never"}

// UpdateSubmodules haalt de submodules op paths op (allemaal als paths leeg is), initialiseert ze
// zo nodig, en zet ze op de commit die de bovenliggende repository vastlegt: `git submodule
// update --init`. Niet recursief: geneste submodules zijn er voor wie de submodule als eigen
// repository opent. Aanmelden gaat zoals bij fetch, via de credential helpers en askpass.
//
// Controleer de URL's vooraf met CheckSubmoduleURL; git zelf weigert daarna nog ext en (sinds
// 2.38.1) lokale paden.
func (r *Runner) UpdateSubmodules(ctx context.Context, root string, paths []string, onProgress func(Progress)) error {
	args := append(slices.Clone(noExtProtocol), "submodule", "update", "--init", "--progress", "--")
	_, err := r.RunProgress(ctx, root, onProgress, append(args, paths...)...)

	return err
}

// relativeURL is een adres ten opzichte van de remote van de bovenliggende repository.
func relativeURL(url string) bool {
	return strings.HasPrefix(url, "./") || strings.HasPrefix(url, "../")
}

// SyncSubmodules zet het adres van de submodules op paths (allemaal als paths leeg is) uit
// .gitmodules in .git/config en in de remote van de submodule zelf: `git submodule sync`. Dat is
// nodig als iemand het adres in .gitmodules wijzigde. Er gaat niets over het netwerk. Controleer de
// adressen vooraf met CheckSubmoduleURL.
func (r *Runner) SyncSubmodules(ctx context.Context, root string, paths []string) error {
	args := append(slices.Clone(noExtProtocol), "submodule", "sync", "--")
	_, err := r.Run(ctx, root, append(args, paths...)...)

	return err
}

// ErrUnsafeURL betekent dat het adres van een submodule een protocol gebruikt dat de app niet
// toestaat, zoals ext::.
var ErrUnsafeURL = errors.New("git: unsafe submodule URL")

// ErrDashHost is een ErrUnsafeURL: de host van het adres begint met "-", en ssh zou hem als optie lezen
// (`ssh://-oProxyCommand=…/x`, `-oProxyCommand=…:x`). Ook voor een kloon van een adres dat de gebruiker typte.
var ErrDashHost = fmt.Errorf("%w: a host that starts with \"-\"", ErrUnsafeURL)

// safeSchemes zijn de schema's die een submodule mag hebben: wat git zelf veilig noemt, plus file.
var safeSchemes = []string{"https", "http", "ssh", "git", "git+ssh", "ssh+git", "file"}

// transportHelper is "<naam>::<adres>": git start dan git-remote-<naam>, en bij ext:: een
// willekeurig commando.
var transportHelper = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+.-]*::`)

// CheckSubmoduleURL weigert een adres waarmee het klonen van een submodule iets anders kan doen
// dan een repository ophalen: ext:: en andere transport-helpers, een onbekend schema (git zoekt
// dan een git-remote-<schema>), en een host of adres dat met "-" begint (ssh zou dat als optie
// lezen). Toegestaan: HTTPS, HTTP, SSH, git://, file://, scp-stijl (git@host:pad) en paden, ook
// relatieve ("../lib.git", ten opzichte van de remote).
func CheckSubmoduleURL(url string) error {
	unsafe := func(reason string) error {
		return fmt.Errorf("%w: %s", ErrUnsafeURL, reason)
	}

	switch {
	case url == "":
		return unsafe("no URL")
	case strings.IndexFunc(url, unicode.IsControl) >= 0:
		return unsafe("control characters")
	case strings.HasPrefix(url, "-"):
		return unsafe(`starts with "-"`)
	}
	if helper := transportHelper.FindString(url); helper != "" {
		return unsafe("a transport helper (" + helper + ")")
	}

	if scheme, rest, ok := strings.Cut(url, "://"); ok && !strings.ContainsAny(scheme, `/\`) {
		if !slices.Contains(safeSchemes, strings.ToLower(scheme)) {
			return unsafe("the protocol " + scheme)
		}
		host := rest
		if i := strings.IndexAny(host, "/"); i >= 0 {
			host = host[:i]
		}
		if _, after, found := strings.Cut(host, "@"); found {
			host = after
		}
		if strings.HasPrefix(host, "-") {
			return ErrDashHost
		}

		return nil
	}

	// scp-stijl: [gebruiker@]host:pad, met de dubbele punt vóór de eerste "/". Een stationsletter
	// (C:\ of C:/) is een pad.
	colon := strings.IndexByte(url, ':')
	slash := strings.IndexAny(url, `/\`)
	if colon > 0 && (slash < 0 || colon < slash) && !isDriveLetter(url) {
		host := url[:colon]
		if _, after, found := strings.Cut(host, "@"); found {
			host = after
		}
		if strings.HasPrefix(host, "-") {
			return ErrDashHost
		}
	}

	return nil
}

func isDriveLetter(url string) bool {
	return len(url) >= 2 && url[1] == ':' && ((url[0] >= 'a' && url[0] <= 'z') || (url[0] >= 'A' && url[0] <= 'Z')) &&
		(len(url) == 2 || url[2] == '/' || url[2] == '\\')
}

// SubmoduleChange is de diff van een submodule: de vastgelegde commit ervoor en erna. Old is leeg
// bij een nieuwe submodule, New bij een verwijderde. Dirty: de werkmap van de submodule heeft
// eigen wijzigingen (alleen bij een diff van de werkmap).
type SubmoduleChange struct {
	Old   string
	New   string
	Dirty bool
}

// subprojectLine is wat git voor een submodule in een diff zet.
var subprojectLine = regexp.MustCompile(`^Subproject commit ([0-9a-f]{40}|[0-9a-f]{64})(-dirty)?$`)

// submoduleChangeOf leest de regels "Subproject commit <hash>" van de diff van een submodule: met
// modus 160000 in de kop, of zonder regel "index" (een submodule op de vastgelegde commit met
// eigen wijzigingen: "-dirty"). Een gewoon bestand met een wijziging heeft altijd een "index".
func submoduleChangeOf(diff FileDiff, header diffHeader) *SubmoduleChange {
	if header.hasIndex && !header.gitlink {
		return nil
	}

	var (
		change SubmoduleChange
		lines  int
	)
	for _, hunk := range diff.Hunks {
		for _, line := range hunk.Lines {
			m := subprojectLine.FindStringSubmatch(line.Content)
			if m == nil {
				return nil
			}
			lines++
			switch line.Kind {
			case LineDeleted:
				change.Old = m[1]
			case LineAdded:
				change.New = m[1]
				change.Dirty = m[2] != ""
			case LineContext:
				change.Old, change.New = m[1], m[1]
			}
		}
	}
	if lines == 0 && !header.gitlink {
		return nil
	}

	return &change
}
