package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Git LFS bewaart een groot bestand buiten de repository; in de repository zelf staat een klein
// tekstbestand, de pointer (https://github.com/git-lfs/git-lfs/blob/main/docs/spec.md):
//
//	version https://git-lfs.github.com/spec/v1
//	oid sha256:4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393
//	size 12345
//
// Een diff toont dan die tekst in plaats van iets wat de gebruiker herkent. Het herkennen hier kan
// zonder git-lfs: het is alleen het lezen van de pointer.

// MaxLFSPointerSize is de grootste pointer volgens de specificatie, met de laatste "\n".
const MaxLFSPointerSize = 1024

// lfsVersions zijn de versies van de specificatie; de tweede is van vóór de naam LFS.
var lfsVersions = []string{"https://git-lfs.github.com/spec/v1", "https://hawser.github.com/spec/v1"}

var (
	lfsOid = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// lfsKey is een sleutel van een pointer: kleine letters, cijfers, punt en streepje.
	lfsKey = regexp.MustCompile(`^[a-z0-9.-]+$`)
)

// LFSPointer is de inhoud van een LFS-pointer: welk object, en hoe groot het echte bestand is.
type LFSPointer struct {
	// Oid is de SHA-256 van het echte bestand, zonder "sha256:".
	Oid  string
	Size int64
}

// ParseLFSPointer leest text als LFS-pointer, en zegt of het er een is: eerst "version", dan de
// andere sleutels op alfabet, met in elk geval een geldige oid en size. Een "\r" voor de "\n" en
// een ontbrekende "\n" aan het eind mogen; git-lfs schrijft ze niet, maar een checkout met
// autocrlf of een editor wel.
func ParseLFSPointer(text string) (LFSPointer, bool) {
	if text == "" || len(text) > MaxLFSPointerSize {
		return LFSPointer{}, false
	}

	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	var (
		pointer       LFSPointer
		hasOid, hasSz bool
		previous      string
	)
	for i, line := range lines {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\r"), " ")
		if !ok || !lfsKey.MatchString(key) {
			return LFSPointer{}, false
		}

		if i == 0 {
			if key != "version" || !isLFSVersion(value) {
				return LFSPointer{}, false
			}

			continue
		}
		if key <= previous {
			return LFSPointer{}, false
		}
		previous = key

		switch key {
		case "oid":
			if !lfsOid.MatchString(value) {
				return LFSPointer{}, false
			}
			pointer.Oid, hasOid = strings.TrimPrefix(value, "sha256:"), true
		case "size":
			size, err := strconv.ParseInt(value, 10, 64)
			if err != nil || size < 0 {
				return LFSPointer{}, false
			}
			pointer.Size, hasSz = size, true
		}
	}

	return pointer, hasOid && hasSz
}

func isLFSVersion(value string) bool {
	for _, version := range lfsVersions {
		if value == version {
			return true
		}
	}

	return false
}

// LFSChange is een diff van een bestand in Git LFS: de pointer ervoor en erna. Old is nil bij een
// nieuw bestand, New bij een verwijderd bestand.
type LFSChange struct {
	Old *LFSPointer
	New *LFSPointer
}

// lfsChangeOf zegt of diff over een LFS-pointer gaat: elke kant die er is, is in zijn geheel een
// pointer. Een pointer is zo kort dat de hunk met drie regels context het hele bestand bevat; een
// kant die halverwege begint of ophoudt, telt niet (zie ParseLFSPointer: "version" vooraan en
// "size" als laatste sleutel).
func lfsChangeOf(diff FileDiff) *LFSChange {
	if diff.Binary || diff.TooLarge || diff.Submodule != nil || len(diff.Hunks) != 1 {
		return nil
	}

	hunk := diff.Hunks[0]
	old, oldOK := diffSide(hunk, hunk.OldStart, hunk.OldLines, LineDeleted)
	added, newOK := diffSide(hunk, hunk.NewStart, hunk.NewLines, LineAdded)
	if !oldOK || !newOK {
		return nil
	}

	var change LFSChange
	if old != "" {
		pointer, ok := ParseLFSPointer(old)
		if !ok {
			return nil
		}
		change.Old = &pointer
	}
	if added != "" {
		pointer, ok := ParseLFSPointer(added)
		if !ok {
			return nil
		}
		change.New = &pointer
	}
	if change.Old == nil && change.New == nil {
		return nil
	}

	return &change
}

// diffSide zet één kant van een hunk weer in elkaar: de contextregels en die van kind. ok is
// onwaar als de hunk niet bij de eerste regel begint; een lege kant (start 0, 0 regels) is "".
func diffSide(hunk Hunk, start, count int, kind LineKind) (string, bool) {
	if count == 0 {
		return "", start == 0
	}
	if start != 1 {
		return "", false
	}

	var b strings.Builder
	for _, line := range hunk.Lines {
		if line.Kind != LineContext && line.Kind != kind {
			continue
		}
		b.WriteString(line.Content)
		if !line.NoNewline {
			b.WriteByte('\n')
		}
	}

	return b.String(), true
}

// LFSVersion geeft de versie van git-lfs ("git-lfs/3.7.1 (…)"), of "" als het niet geïnstalleerd
// is: git kent dan geen "lfs". dir is de map waarin git draait.
func (r *Runner) LFSVersion(ctx context.Context, dir string) (string, error) {
	out, err := r.Read(ctx, dir, "lfs", "version")
	var gitErr *Error
	if errors.As(err, &gitErr) {
		// "git: 'lfs' is not a git command." Elke andere fout van git-lfs zelf betekent ook dat
		// het niet bruikbaar is.
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// lfsAttribute is een regel in .gitattributes die bestanden aan het filter lfs geeft.
var lfsAttribute = regexp.MustCompile(`(^|[ \t])filter=lfs([ \t]|$)`)

// UsesLFS zegt of de repository in root Git LFS gebruikt: een .gitattributes met filter=lfs, in de
// werkmap (ook als hij nog niet gecommit is) of ergens in de index.
func (r *Runner) UsesLFS(ctx context.Context, root string) (bool, error) {
	// Alleen een gewoon bestand: een map of link met die naam leest git ook niet.
	path := filepath.Join(root, ".gitattributes")
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		data, err := os.ReadFile(path)
		if err != nil {
			return false, err
		}
		if attributesUseLFS(string(data)) {
			return true, nil
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	// In een submap: git grep in de index, zonder git-lfs. Exitcode 1 is: niets gevonden. Het
	// patroon is van de app zelf; alleen hier mogen pathspecs een patroon zijn.
	args := []string{"grep", "--cached", "-q", "-E", "-e", `(^|[[:space:]])filter=lfs([[:space:]]|$)`, "--", ":(glob)**/.gitattributes"}
	_, err := r.runEnv(ctx, root, true, nil, args, []string{"GIT_LITERAL_PATHSPECS=0"})
	if isExit(err, 1) {
		return false, nil
	}

	return err == nil, err
}

// attributesUseLFS zegt of de inhoud van een .gitattributes filter=lfs zet, buiten commentaar.
func attributesUseLFS(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") && lfsAttribute.MatchString(line) {
			return true
		}
	}

	return false
}

var lfsLocalOid = regexp.MustCompile(`^[0-9a-f]{64}$`)

// LFSObject leest het object met sha256 oid uit de lokale opslag van Git LFS (lfs/objects in de
// git-map, gedeeld door alle worktrees), hoogstens max bytes. found is onwaar als het object niet
// gedownload is: dan staat er alleen de pointer. Een te groot object geeft ErrBlobTooLarge.
func (r *Runner) LFSObject(ctx context.Context, root, oid string, max int64) (content []byte, found bool, err error) {
	if !lfsLocalOid.MatchString(oid) {
		return nil, false, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "rev-parse", "--git-path", "lfs/objects/"+oid[:2]+"/"+oid[2:4]+"/"+oid)
	if err != nil {
		return nil, false, err
	}
	path := strings.TrimSpace(string(out))
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}

	info, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case !info.Mode().IsRegular():
		return nil, false, nil
	case info.Size() > max:
		return nil, true, ErrBlobTooLarge
	}

	content, err = os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}

	return content, true, nil
}

// LFSPull haalt de LFS-objecten van de huidige commit op en zet ze in de werkmap, in plaats van de
// pointers (`git lfs pull`). Dat is een aanroep over het netwerk.
//
// De runner zet GIT_LITERAL_PATHSPECS=1, voor alle paden die de app zelf meegeeft. git-lfs geeft
// zelf pathspecs door aan git (voor "." en voor wat het uit de index haalt) en dat gaat dan stil
// mis: `git lfs pull` meldt geen fout en laat de pointers staan. Daarom hier uit.
func (r *Runner) LFSPull(ctx context.Context, root string) error {
	_, err := r.runEnv(ctx, root, false, nil, []string{"lfs", "pull"}, []string{"GIT_LITERAL_PATHSPECS=0"})

	return err
}

// LFSPush stuurt de LFS-objecten van de lokale branch naar de LFS-server van remote
// (`git lfs push <remote> refs/heads/<branch>`): wat de commits van de branch verwijzen en de
// server nog niet heeft. Dat is een aanroep over het netwerk. Een gewone `git push` doet dit zelf
// via de pre-push-hook van git-lfs; deze aanroep is voor wie de hook mist of de objecten los wil
// sturen. Zie LFSPull voor GIT_LITERAL_PATHSPECS.
func (r *Runner) LFSPush(ctx context.Context, root, remote, branch string) error {
	if remote == "" || strings.HasPrefix(remote, "-") || branch == "" || strings.HasPrefix(branch, "-") {
		return ErrInvalidRevision
	}

	_, err := r.runEnv(ctx, root, false, nil, []string{"lfs", "push", remote, "refs/heads/" + branch}, []string{"GIT_LITERAL_PATHSPECS=0"})

	return err
}
