package git

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Clone kloont url naar dest, een map die nog niet bestaat of leeg is, en meldt de voortgang. De
// URL staat als los argument na "--": ook een adres dat met "-" begint, leest git dan als adres en
// nooit als optie, en er komt geen shell aan te pas. Aanmelden gaat zoals bij fetch: via de
// credential helpers en anders askpass.
//
// Met submodules haalt git ook de submodules op, en die van hen (--recurse-submodules). Hun
// adressen komen uit de .gitmodules van wie de repository maakte: ext:: weigert git dan altijd
// (zie noExtProtocol), en lokale paden standaard ook (sinds git 2.38.1).
//
// Mislukt git, dan ruimt het zelf meestal op; wordt het afgebroken (ctx), dan niet. Wat er dan
// blijft staan, is aan de aanroeper.
func (r *Runner) Clone(ctx context.Context, url, dest string, submodules bool, onProgress func(Progress)) error {
	args := []string{"clone", "--progress"}
	if submodules {
		args = append(slices.Clone(noExtProtocol), "clone", "--progress", "--recurse-submodules")
	}
	_, err := r.RunProgress(ctx, filepath.Dir(dest), onProgress, append(args, "--", url, dest)...)

	return err
}

// Init maakt een nieuwe repository in de bestaande map dir, met branch als eerste branch.
func (r *Runner) Init(ctx context.Context, dir, branch string) error {
	_, err := r.Run(ctx, dir, "init", "--quiet", "--initial-branch="+branch)

	return err
}

// HostUnknown zegt of een melding van git betekent dat de host uit het adres niet te vinden is:
// bij HTTP(S) van curl, bij SSH van ssh, bij git:// van git zelf.
func HostUnknown(stderr string) bool {
	for _, marker := range []string{"Could not resolve host", "Could not resolve hostname", "unable to look up"} {
		if strings.Contains(stderr, marker) {
			return true
		}
	}

	return false
}

// remoteNotFound zijn de meldingen voor een adres zonder repository: van de forge zelf ("Repository
// not found." bij GitHub over SSH), van git over HTTP(S) ("repository '…' not found"), en bij een
// lokaal pad ("repository '…' does not exist", of "does not appear to be a git repository").
var remoteNotFound = regexp.MustCompile(`(?i)repository not found|does not appear to be a git repository|repository '[^']+' (?:not found|does not exist)`)

// RemoteNotFound zegt of een melding van git betekent dat er op het adres geen repository is. Bij
// veel forges is dat ook de melding als je wel bent aangemeld, maar geen toegang hebt: zo verraden
// ze niet dat een privérepository bestaat.
func RemoteNotFound(stderr string) bool {
	return remoteNotFound.MatchString(stderr)
}
