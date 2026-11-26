package git

import (
	"bytes"
	"context"
	"strconv"
	"strings"
)

// ApplyFile is een bestand dat een patch aanraakt, uit `git apply --numstat -z`.
type ApplyFile struct {
	// Path is het pad na de patch; OldPath is gevuld bij een hernoeming.
	Path    string
	OldPath string
	// Added en Deleted zijn regels; bij een binair bestand is Binary waar en zijn ze 0.
	Added   int
	Deleted int
	Binary  bool
}

// ParseApplyNumstat leest de uitvoer van `git apply --numstat -z`. Een gewone regel is "added\tdeleted\tpad\0"; een
// hernoeming is "added\tdeleted\t\0oud\0nieuw\0"; een binair bestand heeft "-" voor de aantallen.
func ParseApplyNumstat(raw []byte) []ApplyFile {
	files := []ApplyFile{}
	parts := bytes.Split(raw, []byte{0})

	for i := 0; i < len(parts); i++ {
		record := string(parts[i])
		if record == "" {
			continue
		}

		fields := strings.SplitN(record, "\t", 3)
		if len(fields) != 3 {
			continue
		}

		file := ApplyFile{Path: fields[2]}
		if fields[0] == "-" || fields[1] == "-" {
			file.Binary = true
		} else {
			file.Added, _ = strconv.Atoi(fields[0])
			file.Deleted, _ = strconv.Atoi(fields[1])
		}

		if fields[2] == "" {
			// Een hernoeming: de twee paden staan als aparte velden erachter.
			if i+2 >= len(parts) {
				break
			}
			file.OldPath = string(parts[i+1])
			file.Path = string(parts[i+2])
			i += 2
		}

		files = append(files, file)
	}

	return files
}

// ApplyNumstat zegt welke bestanden patch aanraakt, zonder iets te veranderen.
func (r *Runner) ApplyNumstat(ctx context.Context, root string, patch []byte) ([]ApplyFile, error) {
	out, err := r.RunInput(ctx, root, nonNil(patch), "apply", "--numstat", "-z")
	if err != nil {
		return nil, err
	}

	return ParseApplyNumstat(out), nil
}

// ApplyCheck proeft of patch schoon past (git apply --check), zonder iets te veranderen. Met threeWay mag git terugvallen
// op een driewegsamenvoeging. De fout is een *Error met in Stderr wat git daarover zei.
func (r *Runner) ApplyCheck(ctx context.Context, root string, patch []byte, threeWay bool) error {
	args := []string{"apply", "--check"}
	if threeWay {
		args = append(args, "--3way")
	}
	_, err := r.RunInput(ctx, root, nonNil(patch), args...)

	return err
}

// Apply past patch toe op de werkmap (git apply). Met threeWay probeert git bij een botsing een driewegsamenvoeging en
// zet het conflicten in de bestanden; die wijzigingen komen dan ook in de index.
func (r *Runner) Apply(ctx context.Context, root string, patch []byte, threeWay bool) error {
	args := []string{"apply"}
	if threeWay {
		args = append(args, "--3way")
	}
	_, err := r.RunInput(ctx, root, nonNil(patch), args...)

	return err
}

// Am past een patch in mailboxvorm toe als commit (git am). De hooks van de repository blijven uit (--no-verify): een
// patch van een ander hoort geen programma te starten. Mislukt het, dan zet AmAbort alles terug.
func (r *Runner) Am(ctx context.Context, root string, patch []byte, threeWay bool) error {
	args := []string{"am", "--no-verify"}
	if threeWay {
		args = append(args, "--3way")
	}
	_, err := r.RunInput(ctx, root, nonNil(patch), args...)

	return err
}

// AmAbort breekt een mislukte git am af en zet de repository terug zoals hij was.
func (r *Runner) AmAbort(ctx context.Context, root string) error {
	_, err := r.Run(ctx, root, "am", "--abort")

	return err
}

// nonNil geeft een lege slice in plaats van nil, want RunInput geeft bij nil geen stdin mee.
func nonNil(data []byte) []byte {
	if data == nil {
		return []byte{}
	}

	return data
}
