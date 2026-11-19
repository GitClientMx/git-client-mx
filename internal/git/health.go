package git

import (
	"bytes"
	"context"
	"strconv"
	"strings"
)

// De gezondheidscontrole van een repository (de Windows-dokter in package services) kijkt naar
// alle paden in de index. Dat gaat met één `git ls-files` en één `git cat-file --batch-check`,
// hoe groot de repository ook is: nooit een git-proces per bestand.

// TrackedFile is een pad in de index, met wat de gezondheidscontrole erover wil weten.
type TrackedFile struct {
	Path string
	// Mode is de modus uit de index: "100644" of "100755" (een bestand), "120000" (een link) of
	// "160000" (een submodule).
	Mode string
	Hash string
	// EOL zegt hoe de regeleinden van de blob in de index zijn: "lf", "crlf", "mixed", "none"
	// (geen regeleinde) of "-text" (binair, volgens git); leeg voor een link of submodule.
	EOL string
	// Attr is wat .gitattributes voor de regeleinden van dit pad zegt: "" (niets), "-text",
	// "text", "text eol=lf", "text eol=crlf", "text=auto", "text=auto eol=lf" of
	// "text=auto eol=crlf".
	Attr string
	// Size is de grootte van de blob in bytes; -1 voor een submodule of een blob die er niet is.
	Size int64
}

// IsFile zegt of het pad een gewoon bestand is (geen link of submodule).
func (e TrackedFile) IsFile() bool {
	return e.Mode == "100644" || e.Mode == "100755"
}

// noLazyFetch laat git een blob die in een partial clone ontbreekt overslaan in plaats van hem
// van de remote te halen; zonder dit zou de controle in zo'n repository per blob gaan ophalen.
// Git kent de variabele sinds 2.44; oudere versies negeren hem.
var noLazyFetch = []string{"GIT_NO_LAZY_FETCH=1"}

// TrackedFiles geeft elk pad in de index van root, op volgorde van git, met regeleinden,
// attributen en de grootte van de blob. Een pad met een conflict (meerdere stages) staat er één
// keer in.
//
// `ls-files --format` kan ook de grootte geven, maar pas sinds git 2.42 (%(objectsize)), en tot
// 2.41 had --format een fout in %(path); de app ondersteunt 2.40. Daarom --stage --eol, en de
// groottes daarna in één keer uit cat-file.
func (r *Runner) TrackedFiles(ctx context.Context, root string) ([]TrackedFile, error) {
	out, err := r.runEnv(ctx, root, true, nil, []string{"ls-files", "-z", "--stage", "--eol"}, noLazyFetch)
	if err != nil {
		return nil, err
	}

	entries := parseTrackedFiles(out)
	if err := r.blobSizes(ctx, root, entries); err != nil {
		return nil, err
	}

	return entries, nil
}

// parseTrackedFiles leest de uitvoer van `ls-files -z --stage --eol`: per pad
// "<modus> <hash> <stage>\ti/<eol> w/<eol> attr/<attr>\t<pad>\0". De velden van --eol zijn
// opgevuld met spaties; attr kan zelf een spatie bevatten ("text eol=lf"), maar geen tab.
func parseTrackedFiles(out []byte) []TrackedFile {
	var entries []TrackedFile

	for record := range bytes.SplitSeq(out, []byte{0}) {
		stage, rest, ok := bytes.Cut(record, []byte{'\t'})
		if !ok {
			continue
		}
		eol, path, ok := bytes.Cut(rest, []byte{'\t'})
		if !ok {
			continue
		}
		fields := strings.Fields(string(stage))
		if len(fields) != 3 {
			continue
		}

		entry := TrackedFile{Path: string(path), Mode: fields[0], Hash: fields[1], Size: -1}
		// Een pad met een conflict staat er per stage; de stages van één pad volgen elkaar op.
		if n := len(entries); n > 0 && entries[n-1].Path == entry.Path {
			continue
		}

		info, attr, _ := strings.Cut(string(eol), "attr/")
		for field := range strings.FieldsSeq(info) {
			if value, ok := strings.CutPrefix(field, "i/"); ok {
				entry.EOL = value
			}
		}
		entry.Attr = strings.TrimSpace(attr)
		entries = append(entries, entry)
	}

	return entries
}

// blobSizes vult Size in voor de bestanden en links in entries, met één `cat-file --batch-check`
// voor alle blobs samen. De hashes gaan via stdin: geen grens aan het aantal.
func (r *Runner) blobSizes(ctx context.Context, root string, entries []TrackedFile) error {
	var input bytes.Buffer
	seen := map[string]bool{}
	for _, entry := range entries {
		if entry.Mode == "160000" || seen[entry.Hash] {
			continue
		}
		seen[entry.Hash] = true
		input.WriteString(entry.Hash + "\n")
	}
	if input.Len() == 0 {
		return nil
	}

	out, err := r.runEnv(ctx, root, true, input.Bytes(), []string{"cat-file", "--batch-check=%(objectname) %(objectsize)"}, noLazyFetch)
	if err != nil {
		return err
	}

	sizes := make(map[string]int64, len(seen))
	for line := range strings.SplitSeq(string(out), "\n") {
		// Een ontbrekende blob geeft "<hash> missing"; die krijgt geen grootte.
		hash, size, _ := strings.Cut(line, " ")
		if n, err := strconv.ParseInt(size, 10, 64); err == nil {
			sizes[hash] = n
		}
	}

	for i := range entries {
		if size, ok := sizes[entries[i].Hash]; ok && entries[i].Mode != "160000" {
			entries[i].Size = size
		}
	}

	return nil
}

// HealthConfig zijn de instellingen die de gezondheidscontrole laat zien, zoals git ze in de
// repository gebruikt (uit welke scope ook).
type HealthConfig struct {
	// LongPaths is core.longpaths: Git for Windows kan dan paden boven 260 tekens aan.
	LongPaths bool
	// AutoCRLF is core.autocrlf: "true", "false" of "input"; leeg als hij nergens staat (dan
	// doet git niets met regeleinden). AutoCRLFScope zegt waar hij staat: "system", "global",
	// "local", …
	AutoCRLF      string
	AutoCRLFScope string
}

// HealthConfig leest core.longpaths en core.autocrlf in root.
func (r *Runner) HealthConfig(ctx context.Context, root string) (HealthConfig, error) {
	var config HealthConfig

	out, err := r.Read(ctx, root, "config", "--type=bool", "--get", "core.longpaths")
	switch {
	case isExit(err, 1):
	case err != nil:
		return HealthConfig{}, err
	default:
		config.LongPaths = strings.TrimSpace(string(out)) == "true"
	}

	out, err = r.Read(ctx, root, "config", "--show-scope", "-z", "--get", "core.autocrlf")
	switch {
	case isExit(err, 1):
	case err != nil:
		return HealthConfig{}, err
	default:
		// "<scope>\0<waarde>\0"
		scope, value, _ := strings.Cut(strings.TrimSuffix(string(out), "\x00"), "\x00")
		config.AutoCRLF = autoCRLFValue(value)
		config.AutoCRLFScope = scope
	}

	return config, nil
}

// autoCRLFValue maakt van core.autocrlf "true", "false" of "input", zoals git hem leest: een
// boolean mag ook "yes", "on" of "1" zijn, en een sleutel zonder waarde is waar.
func autoCRLFValue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "input":
		return "input"
	case "", "true", "yes", "on", "1":
		return "true"
	case "false", "no", "off", "0":
		return "false"
	}

	return value
}
