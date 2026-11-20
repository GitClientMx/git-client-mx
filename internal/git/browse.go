package git

import (
	"bytes"
	"context"
	"strconv"
	"strings"
)

// BrowseKind is wat een regel in een boom is.
type BrowseKind string

// De soorten regels in een boom.
const (
	BrowseFile      BrowseKind = "file"
	BrowseDirectory BrowseKind = "directory"
	// BrowseSubmodule is een gitlink: een commit van een andere repository.
	BrowseSubmodule BrowseKind = "submodule"
	BrowseSymlink   BrowseKind = "symlink"
)

// BrowseEntry is een bestand of map in de boom van een commit.
type BrowseEntry struct {
	Name string
	// Path is het pad vanaf de root van de repository, met "/".
	Path string
	Kind BrowseKind
	// Size is de grootte in bytes; bij een map of submodule 0.
	Size int64
}

// ListBrowse geeft wat er direct in map dir van commit hash staat ("" is de root), mappen eerst en dan op naam. Een map
// die er niet is, geeft nil en geen fout.
func (r *Runner) ListBrowse(ctx context.Context, root, hash, dir string) ([]BrowseEntry, error) {
	if !ValidHash(hash) {
		return nil, ErrInvalidRevision
	}

	spec := hash
	if dir != "" {
		spec = hash + ":" + dir
	}

	out, err := r.Read(ctx, root, "ls-tree", "-z", "-l", spec)
	if isExit(err, 128) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var entries []BrowseEntry
	for _, record := range bytes.Split(out, []byte{0}) {
		if entry, ok := parseBrowseEntry(string(record), dir); ok {
			entries = append(entries, entry)
		}
	}

	sortBrowse(entries)

	return entries, nil
}

// parseBrowseEntry leest "<modus> <soort> <hash> <grootte>\t<naam>"; de grootte is "-" bij een map of submodule.
func parseBrowseEntry(record, dir string) (BrowseEntry, bool) {
	info, name, found := strings.Cut(record, "\t")
	if !found {
		return BrowseEntry{}, false
	}

	fields := strings.Fields(info)
	if len(fields) < 4 {
		return BrowseEntry{}, false
	}

	entry := BrowseEntry{Name: name, Path: name}
	if dir != "" {
		entry.Path = dir + "/" + name
	}

	switch {
	case fields[1] == "tree":
		entry.Kind = BrowseDirectory
	case fields[1] == "commit":
		entry.Kind = BrowseSubmodule
	case fields[0] == "120000":
		entry.Kind = BrowseSymlink
	default:
		entry.Kind = BrowseFile
	}
	if size, err := strconv.ParseInt(fields[3], 10, 64); err == nil {
		entry.Size = size
	}

	return entry, true
}

// sortBrowse zet mappen (en submodules) vóór bestanden en sorteert dan op naam, zonder op hoofdletters te letten.
func sortBrowse(entries []BrowseEntry) {
	rank := func(e BrowseEntry) int {
		if e.Kind == BrowseDirectory || e.Kind == BrowseSubmodule {
			return 0
		}

		return 1
	}

	// Insertion sort: een map heeft zelden veel regels, en het houdt de volgorde stabiel zonder extra import.
	for i := 1; i < len(entries); i++ {
		for j := i; j > 0; j-- {
			a, b := entries[j-1], entries[j]
			if rank(a) < rank(b) || (rank(a) == rank(b) && strings.ToLower(a.Name) <= strings.ToLower(b.Name)) {
				break
			}
			entries[j-1], entries[j] = b, a
		}
	}
}

// IsBinaryContent zegt of data er binair uitziet: een NUL in de eerste 8000 bytes, zoals git zelf beoordeelt.
func IsBinaryContent(data []byte) bool {
	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}

	return bytes.IndexByte(head, 0) >= 0
}
