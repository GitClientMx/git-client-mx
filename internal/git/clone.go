package git

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
	return r.CloneWith(ctx, url, dest, CloneOptions{Submodules: submodules}, onProgress)
}

// CloneOptions zijn de keuzes bij het klonen van een grote repository.
type CloneOptions struct {
	// Submodules haalt ook de submodules op (--recurse-submodules).
	Submodules bool
	// Blobless haalt de inhoud van bestanden pas op als git ze nodig heeft (--filter=blob:none, een partial
	// clone): de geschiedenis komt meteen, de bestanden bij het uitchecken, een diff of een blame. Een server
	// die filteren niet kent, geeft een gewone, volledige clone; git meldt dat dan alleen.
	Blobless bool
	// Depth haalt alleen de laatste Depth commits op (--depth, een shallow clone), van één branch; 0 is alles.
	Depth int
}

// MaxCloneDepth is het grootste aantal commits dat Depth mag zijn: meer is geen ondiepe clone meer.
const MaxCloneDepth = 100_000

// CloneWith is Clone met de keuzes uit opts. Met Depth en Submodules krijgen ook de submodules die diepte
// (--shallow-submodules).
func (r *Runner) CloneWith(ctx context.Context, url, dest string, opts CloneOptions, onProgress func(Progress)) error {
	args := []string{"clone", "--progress"}
	if opts.Submodules {
		args = append(slices.Clone(noExtProtocol), "clone", "--progress", "--recurse-submodules")
	}
	if opts.Blobless {
		args = append(args, "--filter=blob:none")
	}
	if opts.Depth > 0 {
		args = append(args, "--depth="+strconv.Itoa(opts.Depth))
		if opts.Submodules {
			args = append(args, "--shallow-submodules")
		}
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

// unreachable zijn de meldingen voor een server die niet antwoordt: de host is wel te vinden, maar er
// komt geen verbinding. Van ssh ("ssh: connect to host h port 22: Connection timed out"), van curl bij
// HTTP(S) ("Failed to connect to h port 443 after 21 ms: Couldn't connect to server", of zonder host
// "Connection timed out after … milliseconds") en van git zelf bij git:// ("unable to connect to h:").
var unreachable = regexp.MustCompile(`(?m)ssh: connect to host (\S+) port \d+|Failed to connect to (\S+) port \d+|unable to connect to (\S+):\s*$|Connection timed out after \d+ milliseconds`)

// Unreachable zegt of een melding van git betekent dat de server niet antwoordde: hij staat uit, het
// netwerk is weg, of een firewall houdt de verbinding tegen. host is de server uit de melding, of leeg
// als de melding hem niet noemt.
func Unreachable(stderr string) (host string, ok bool) {
	match := unreachable.FindStringSubmatch(stderr)
	if match == nil {
		return "", false
	}

	for _, group := range match[1:] {
		if group != "" {
			return group, true
		}
	}

	return "", true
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
