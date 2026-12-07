package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"git-client-mx/internal/settings"
)

// Het testcommando van de merge-wachtrij kan op Windows in WSL draaien in plaats van in cmd.exe:
// per repository, in settings.TestEnvironment. Git-processen zijn op Windows veel duurder dan op
// Linux, en een testsuite die er tienduizenden start, duurt daar minuten in plaats van seconden.
//
// De proef-merge wordt dan uitgecheckt zoals git op Linux dat doet (git.AddDetachedWorktreeLF), in
// dezelfde tijdelijke map als anders. De app start wsl.exe met wslTrialScript, dat in WSL naar die
// map gaat (wslPath vertaalt C:\... naar /mnt/c/...), hem kopieert naar het Linux-bestandssysteem
// en het commando daar draait in een login-shell, met een lege globale git-config: die van WSL kan
// naar de Credential Manager van Windows wijzen. Ontbreekt WSL of de gekozen distributie, dan zegt
// de wachtrij dat; hij valt nooit stil terug op cmd.exe.
//
// Waarom de kopie: /mnt/c is 9P, een netwerkprotocol naar Windows, en elk bestand dat een test
// opent of schrijft is daar een rondreis. Gemeten met de tests van deze app (4 cores): `go test`
// ruim twee minuten op /mnt/c en 38 s op ext4, `npm ci` 106 s tegen 10 s. Parallel kopiëren kost
// een paar seconden, en de checkout zelf blijft wat hij was (git op Windows, met LFS en
// .gitattributes); alleen waar het commando draait verandert.

// WSLRunner start wsl.exe met args, met stdout en stderr naar out; in de desktop-app
// desktop.RunWSL. Afbreken via ctx sluit de stdin van wsl.exe: daarop stopt wslScript het commando
// in WSL, want wsl.exe stoppen alleen laat de Linux-processen doorlopen. Een fout is er alleen als
// wsl.exe niet kon starten of afgebroken werd; anders is exitCode die van wsl.exe, en dat is die
// van het programma in WSL als het daar kwam.
type WSLRunner func(ctx context.Context, args []string, out io.Writer) (exitCode int, err error)

// TestEnvironmentSettings bewaart per repository waar het testcommando draait; in de desktop-app
// de instellingen. De implementatie van TestCommands hoeft dit niet te kennen: dan draait het
// altijd in de shell van de app.
type TestEnvironmentSettings interface {
	TestEnvironment(repository string) (settings.TestEnvironment, error)
	SetTestEnvironment(repository string, environment settings.TestEnvironment) error
}

// UseWSL laat de wachtrij testcommando's in WSL draaien met run; zonder (Linux, macOS, de
// servermodus) is de keuze er niet. Een losse functie en geen methode van MergeQueue: Wails zou
// die aan de frontend geven.
func UseWSL(q *MergeQueue, run WSLRunner) {
	q.wsl = run
}

const (
	// wslListTimeout is hoe lang `wsl.exe --list` mag duren. Het start geen distributie, maar de
	// WSL-dienst kan na het opstarten van Windows even nodig hebben.
	wslListTimeout = 30 * time.Second
	// maxDistroName is hoe lang de naam van een distributie mag zijn.
	maxDistroName = 64
)

// errWSLUnsupported: de app kan hier geen WSL starten.
var errWSLUnsupported = errors.New("running tests in WSL is only possible in the desktop app on Windows")

// distroName is wat WSL als naam van een distributie toelaat. Hij begint niet met een streepje,
// zodat wsl.exe hem nooit als optie leest.
var distroName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// SetTestEnvironment bewaart waar het testcommando van de repository in root draait: in de shell
// van de app, of in WSL, met een distributie of de standaarddistributie (leeg). WSL kan alleen als
// de app het hier kan starten (zie UseWSL). Verandert er iets, dan begint wat al klaarstaat opnieuw.
func (q *MergeQueue) SetTestEnvironment(ctx context.Context, root string, environment settings.TestEnvironment) error {
	environment.Distro = strings.TrimSpace(environment.Distro)
	// Zonder WSL blijft alleen over dat het aanbod is afgeslagen; met WSL is het aanbod aangenomen.
	if environment.WSL {
		environment.Declined = false
	} else {
		environment = settings.TestEnvironment{Declined: environment.Declined}
	}
	if environment.Distro != "" && (len(environment.Distro) > maxDistroName || !distroName.MatchString(environment.Distro)) {
		return invalidArgument("not a WSL distribution name: " + literalLine(environment.Distro, maxDistroName))
	}
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	store, ok := q.tests.(TestEnvironmentSettings)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "choosing where the tests run is only possible in the desktop app"}
	}
	if environment.WSL && q.wsl == nil {
		return &Error{Code: CodeUnsupported, Detail: errWSLUnsupported.Error()}
	}
	current, currentErr := store.TestEnvironment(rq.main)
	if currentErr == nil && current == environment {
		return nil
	}
	if err := store.SetTestEnvironment(rq.main, environment); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	// Alleen het aanbod afslaan verandert niets aan waar de tests draaien: dan begint er niets opnieuw.
	if currentErr == nil && current.WSL == environment.WSL && current.Distro == environment.Distro {
		q.changed(rq)

		return nil
	}

	q.mu.Lock()
	for _, entry := range rq.items {
		if entry.item.State != QueueWaiting {
			entry.restart()
		}
	}
	q.mu.Unlock()
	q.changed(rq)

	return nil
}

// WSLDistributions zijn de WSL-distributies op deze computer, voor de keuze in de frontend: zonder
// die van Docker Desktop, waarin niemand test. Een fout als de app hier geen WSL kan starten, of
// als WSL er niet is.
func (q *MergeQueue) WSLDistributions(ctx context.Context) ([]string, error) {
	if q.wsl == nil {
		return nil, &Error{Code: CodeUnsupported, Detail: errWSLUnsupported.Error()}
	}
	installed, err := q.listWSL(ctx)
	if err != nil {
		return nil, &Error{Code: CodeUnsupported, Detail: err.Error()}
	}

	return slices.DeleteFunc(installed, func(name string) bool {
		return strings.HasPrefix(strings.ToLower(name), "docker-desktop")
	}), nil
}

// testEnvironment is waar het testcommando van de repository met hoofdwerkmap main draait; zonder
// instellingen in de shell van de app.
func (q *MergeQueue) testEnvironment(main string) (settings.TestEnvironment, error) {
	store, ok := q.tests.(TestEnvironmentSettings)
	if !ok {
		return settings.TestEnvironment{}, nil
	}

	return store.TestEnvironment(main)
}

// wslReady zegt waarom het testcommando niet in distro kan draaien (leeg: de standaarddistributie),
// of nil als het kan: WSL moet er zijn, met die distributie.
func (q *MergeQueue) wslReady(ctx context.Context, distro string) error {
	if q.wsl == nil {
		return errWSLUnsupported
	}
	installed, err := q.listWSL(ctx)
	if err != nil {
		return err
	}
	switch {
	case distro == "" && len(installed) == 0:
		return errors.New(`WSL has no Linux distribution: install one with "wsl --install", or switch off Run in WSL for the test command`)
	case distro != "" && !slices.ContainsFunc(installed, func(name string) bool { return strings.EqualFold(name, distro) }):
		return fmt.Errorf("the WSL distribution %q is not installed (installed: %s): choose another one for the test command",
			distro, installedText(installed))
	}

	return nil
}

// listWSL zijn de geïnstalleerde distributies, zoals `wsl.exe --list --quiet` ze noemt.
func (q *MergeQueue) listWSL(ctx context.Context) ([]string, error) {
	listCtx, cancel := context.WithTimeout(ctx, wslListTimeout)
	defer cancel()

	var out bytes.Buffer
	code, err := q.wsl(listCtx, []string{"--list", "--quiet"}, &out)
	switch {
	case errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist):
		return nil, errors.New(`WSL is not installed: wsl.exe was not found. Install it with "wsl --install", or switch off Run in WSL for the test command`)
	case err != nil:
		return nil, fmt.Errorf("WSL did not answer: %w", err)
	case code != 0:
		// Zonder distributie zegt WSL dat zo, met een exitcode; in de taal van Windows.
		reason := firstLine(wslText(out.Bytes()))
		if reason == "" {
			reason = fmt.Sprintf("wsl.exe --list stopped with exit code %d", code)
		}

		return nil, fmt.Errorf("WSL is not ready: %s", reason)
	}

	return parseWSLList(out.Bytes()), nil
}

// installedText noemt de distributies voor een foutmelding.
func installedText(installed []string) string {
	if len(installed) == 0 {
		return "none"
	}

	return strings.Join(installed, ", ")
}

// runConfigured draait het testcommando van de repository in root in dir, op de plek die de
// repository daarvoor koos (zie SetTestEnvironment): voor wie buiten de wachtrij dezelfde tests
// draait, zoals bisect. Is WSL gekozen maar ontbreekt het, dan een fout; nooit stil cmd.exe.
func (q *MergeQueue) runConfigured(ctx context.Context, root, dir, command string, out io.Writer) (int, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return -1, err
	}
	environment, err := q.testEnvironment(rq.main)
	if err != nil {
		return -1, err
	}
	if environment.WSL {
		if err := q.wslReady(ctx, environment.Distro); err != nil {
			return -1, err
		}
	}

	return q.runIn(ctx, environment, dir, command, out)
}

// runIn draait command in dir: in de shell van de app, of in WSL als environment dat zegt. In WSL
// draait het in dir zelf, ook als dat op /mnt/c staat: dir kan de werkmap van de gebruiker zijn,
// zoals bij bisect, en wat het commando daar schrijft, hoort daar te blijven.
func (q *MergeQueue) runIn(ctx context.Context, environment settings.TestEnvironment, dir, command string, out io.Writer) (int, error) {
	return q.runWith(ctx, environment, wslScript, dir, command, out)
}

// runTrialIn is runIn voor een tijdelijke checkout die na afloop weggaat, zoals de proef-merge van
// de wachtrij: in WSL draait het commando dan in een kopie op het Linux-bestandssysteem
// (wslTrialScript), wat vele malen sneller is dan op /mnt/c.
func (q *MergeQueue) runTrialIn(ctx context.Context, environment settings.TestEnvironment, dir, command string, out io.Writer, reports ...string) (int, error) {
	var extra []string
	if len(reports) > 0 {
		// De rapporten staan na de vlag voor de caches, die alleen de blijvende kopie gebruikt (wslBringBack).
		extra = append([]string{"0"}, reports...)
	}

	return q.runWith(ctx, environment, wslTrialScript, dir, command, out, extra...)
}

// runPersistentIn is runTrialIn voor de blijvende proef-worktree (merge_queue_persistent.go): in WSL
// werkt wslPersistentScript de ene kopie op ext4 bij in plaats van een nieuwe te maken, en laat hem
// staan. keptCaches false zegt dat de caches daarin weg moeten (andere lockfile, of een nieuwe worktree).
func (q *MergeQueue) runPersistentIn(ctx context.Context, environment settings.TestEnvironment, dir, command string, out io.Writer, keptCaches bool, reports ...string) (int, error) {
	if !environment.WSL {
		return q.run(ctx, dir, command, out)
	}
	flag := "0"
	if keptCaches {
		flag = "1"
	}

	return q.runWith(ctx, environment, wslPersistentScript, dir, command, out, append([]string{flag}, reports...)...)
}

// runWith draait command in dir, in WSL met script (wslScript, wslTrialScript of wslPersistentScript);
// extra zijn argumenten voor het script na het commando.
func (q *MergeQueue) runWith(ctx context.Context, environment settings.TestEnvironment, script, dir, command string, out io.Writer, extra ...string) (int, error) {
	if !environment.WSL {
		return q.run(ctx, dir, command, out)
	}
	if q.wsl == nil {
		return -1, errWSLUnsupported
	}
	toWSL := q.wslDir
	if toWSL == nil {
		toWSL = wslPath
	}
	linux, err := toWSL(dir)
	if err != nil {
		return -1, err
	}

	code, err := q.wsl(ctx, wslArgsFor(script, environment.Distro, linux, dir, command, extra...), out)
	if err == nil && (code < 0 || code > 255) {
		// Een Linux-proces eindigt met 0 tot 255. Een andere code komt van wsl.exe zelf, zoals
		// 0xffffffff als de distributie niet startte; wat wsl.exe erover zei, staat in out.
		return -1, fmt.Errorf("wsl.exe failed with exit code %#x", uint32(code))
	}

	return code, err
}

// wslArgs zijn de argumenten van wsl.exe om command in WSL te draaien, in distro (leeg: de
// standaarddistributie), in de map die in WSL linux heet en op Windows windows. Met --exec komt
// elk argument ongewijzigd in sh aan, zonder de shell van de gebruiker ertussen: het commando
// hoeft dus niet nog eens gequote te worden. --cd gebruikt de app niet: met een map die WSL niet
// kent, draait wsl.exe het commando gewoon in /.
func wslArgs(distro, linux, windows, command string) []string {
	return wslArgsFor(wslScript, distro, linux, windows, command)
}

// wslArgsFor is wslArgs met script (wslScript of wslTrialScript), dat dezelfde argumenten krijgt.
func wslArgsFor(script, distro, linux, windows, command string, extra ...string) []string {
	var args []string
	if distro != "" {
		args = append(args, "--distribution", distro)
	}

	return append(append(args, "--exec", "sh", "-c", script, "git-client-mx", linux, windows, command), extra...)
}

// wslScript draait in WSL met sh; $1 is de map in WSL, $2 dezelfde map met zijn Windows-pad en $3
// het testcommando. Het bestaat uit wslEnter en wslRun; per stap:
//
//  1. Naar de map. Koppelt WSL de schijven niet onder /mnt (automount.root in /etc/wsl.conf), dan
//     vertaalt wslpath het Windows-pad; lukt ook dat niet, dan exitcode 126 met een melding. Die
//     schrijft printf en niet echo: echo van dash leest de backslashes in C:\...\a1b2 als \a.
//  2. De stdin van wsl.exe bewaren op fd 3: een achtergrondproces krijgt anders /dev/null.
//  3. Het commando in een eigen sessie en procesgroep (setsid), in een login-shell, zodat PATH
//     bevat wat ~/.profile toevoegt, zoals /usr/local/go/bin. Pas daarna de omgeving: een lege
//     globale en geen systeem-git-config, zodat geen credential helper uit WSL of Windows
//     meedoet, en CI=true zoals in de shell van de app (ShellEnv). stdin is /dev/null.
//     GIT_CEILING_DIRECTORIES is de map zelf: het .git-bestand van een worktree wijst naar een
//     Windows-pad (C:/...) dat git in WSL niet kent, en een test die git in een submap start zou
//     daar op stranden ("not a git repository"). Zo zoekt git niet omhoog tot in de worktree.
//  4. De waakhond, in een eigen procesgroep: hij leest de stdin van wsl.exe tot die dicht is en
//     stopt dan de procesgroep van het commando. Afbreken sluit die stdin (desktop.RunWSL), en
//     stopt wsl.exe of de app, dan sluit WSL hem zelf. Het pid erbij, voor het geval setsid nog
//     niet gebeurd is.
//  5. Wachten op het commando, en daarna de waakhond stoppen en wat het commando nog liet draaien,
//     zoals een vergeten testserver: dat doet het Job object op Windows ook.
//
// kill -s KILL -- -pid is de vorm die ook dash (de sh van Debian en Ubuntu) kent.
const wslScript = wslEnter + "\n" + wslRun + "\n" + `exit "$code"`

// wslTrialScript is wslScript voor een tijdelijke checkout, zoals de proef-merge: na stap 1 kopieert
// wslCopy hem naar het Linux-bestandssysteem en draait het commando in die kopie. Daarna gaat de
// kopie weg; de checkout op Windows ruimt de wachtrij zelf op.
var wslTrialScript = wslEnter + "\n" + wslOrigin + "\n" + wslCopy + "\n" + wslRun + "\n" + wslBringBack + "\n" + wslRemoveCopy + "\n" + `exit "$code"`

// wslPersistentScript is wslTrialScript voor de blijvende proef-worktree (A3): wslSync werkt de ene
// kopie op ext4 voor deze repository bij met wat er op Windows veranderde, en de kopie blijft na afloop
// staan, met zijn caches. $4 is "1" als de caches mogen blijven staan, "0" als ze weg moeten.
var wslPersistentScript = wslEnter + "\n" + wslOrigin + "\n" + wslSync + "\n" + wslRun + "\n" + wslBringBack + "\n" + `exit "$code"`

// wslOrigin onthoudt de checkout op Windows, voordat het script naar de kopie gaat.
const wslOrigin = `origin=$PWD`

// wslBringBack zet de dekkingsrapporten (de argumenten na $4, zie queue_coverage.go) uit de kopie
// terug in de checkout op Windows, waar de app ze leest. De branch kan van een rapport of zijn map een
// symlink maken: daarom moet het rapport echt in de kopie liggen en de doelmap echt in de checkout.
// Van een te groot rapport gaat er net genoeg mee om te zien dat het te groot is.
var wslBringBack = `if [ "$#" -gt 4 ] && [ "$PWD" != "$origin" ]; then
  from=$(pwd -P) to=$(cd -- "$origin" && pwd -P)
  shift 4
  for report do
    real=$(realpath -- "$report" 2>/dev/null) || continue
    case $real in "$from"/*) [ -f "$real" ] || continue;; *) continue;; esac
    dir=$(realpath -m -- "$to/$(dirname -- "$report")") || continue
    case $dir/ in "$to"/*) ;; *) continue;; esac
    mkdir -p -- "$dir" && head -c ` + strconv.Itoa(maxCoverageBytes+1) + ` -- "$real" > "$dir/$(basename -- "$report")"
  done
fi`

// wslKeepFind zijn de find-uitdrukkingen voor de namen in trialKeep (de caches die een ronde laat staan),
// en wslKeepRsync dezelfde namen als uitsluitingen voor rsync: wat uitgesloten is, wordt ook niet gewist.
var wslKeepFind, wslKeepRsync = func() (string, string) {
	var find, rsync []string
	for _, name := range trialKeep {
		find = append(find, `-name '`+name+`'`)
		rsync = append(rsync, `--exclude='`+name+`'`)
	}

	return `\( ` + strings.Join(find, " -o ") + ` \) -prune`, strings.Join(rsync, " ")
}()

// wslSync is wslCopy voor een kopie die blijft: de map waarin wslEnter ging (src) wordt bijgewerkt in
// persist-<naam van die map> onder wslTrialCopies, en het commando draait daarin; $copy is leeg, want
// niets hoeft na afloop weg. Regel voor regel:
//
//  1. Kopieën die 14 dagen ongebruikt bleven, en wegwerpkopieën ouder dan staleTrialAge, gaan weg. Een
//     blijvende kopie die nu bijgewerkt wordt, krijgt een nieuwe wijzigingstijd (touch) en blijft zo.
//  2. $4 is "0": dan de caches (trialKeep) in de kopie weg. Anders zou een node_modules van een andere
//     lockfile blijven staan.
//  3. Bestaat de kopie al en is rsync er, dan rsync -a --delete van src naar de kopie. Dat zet elk
//     bestand terug waarvan grootte of wijzigingstijd afwijkt (dus wat git op Windows opnieuw schreef, en
//     wat de vorige ronde in de kopie wijzigde) en wist wat er in de kopie staat en in src niet (wat de
//     vorige ronde maakte, zoals dist/, en wat git verwijderde), behalve de caches. Zo test een ronde
//     precies de checkout, en slaagt hij niet op een overblijfsel. Op 9P duurt dit ruim een seconde, tegen
//     enkele seconden voor opnieuw kopiëren.
//  4. Anders (de eerste ronde, of geen rsync) de kopie opnieuw maken, zoals wslCopy: eerst de mappen, dan
//     de bestanden met tot 16 cp's tegelijk. Zonder rsync gaan de caches dan weg, en is er dus geen
//     winst, maar ook geen risico.
//  5. Lukt iets hiervan niet, dan gaat de kopie weg en draait het commando zoals vroeger op /mnt/c, met
//     een regel in de uitvoer: trager, maar dezelfde test.
var wslSync = `src=$PWD copy= base="` + wslTrialCopies + `"
key=${src##*/}
mkdir -p -- "$base" 2>/dev/null && { find "$base" -mindepth 1 -maxdepth 1 ! -name '` + persistentTrialPrefix + `*' -mmin +` + strconv.Itoa(int(staleTrialAge/time.Minute)) + ` -exec rm -rf -- {} + ; find "$base" -mindepth 1 -maxdepth 1 -name '` + persistentTrialPrefix + `*' -mmin +` + strconv.Itoa(int(persistentTrialAge/time.Minute)) + ` -exec rm -rf -- {} + ; } 2>/dev/null
dest=$base/$key
if [ "$4" = 0 ] && [ -d "$dest" ]; then find "$dest" ` + wslKeepFind + ` -exec rm -rf -- {} + 2>/dev/null; fi
if { if [ -d "$dest" ] && command -v rsync >/dev/null 2>&1; then rsync -a --delete ` + wslKeepRsync + ` ./ "$dest"/; else rm -rf -- "$dest" && mkdir -p -- "$dest" && find . -type d -print0 | xargs -0 sh -c 'cd -- "$0" && mkdir -p -- "$@"' "$dest" && find . ! -type d -print0 | xargs -0 -n 32 -P 16 sh -c 'for f do cp -p -- "$f" "$0/$f" || exit 1; done' "$dest"; fi; } 2>/dev/null && touch -- "$dest" && cd -- "$dest"; then :; else
  cd -- "$src" && rm -rf -- "$dest"
  printf 'git-client-mx: could not update the persistent trial copy on the Linux file system; the tests run on %s instead, which is slower\n' "$2" >&2
fi`

// wslEnter is stap 1 van wslScript.
const wslEnter = `cd -- "$1" 2>/dev/null || { d=$(wslpath -u "$2" 2>/dev/null) && [ -n "$d" ] && cd -- "$d"; } || { printf 'git-client-mx: WSL cannot reach the trial checkout %s\n' "$2" >&2; exit 126; }`

// wslRun zijn stap 2 tot en met 5 van wslScript; ze draaien het commando in $PWD, en zetten code.
const wslRun = `exec 3<&0
setsid sh -lc 'cd -- "$1" && export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CEILING_DIRECTORIES="$1" CI=true && eval "$2"' git-client-mx "$PWD" "$3" </dev/null &
pid=$!
setsid sh -c 'cat >/dev/null 2>&1; kill -s KILL -- -"$1" "$1" 2>/dev/null' git-client-mx "$pid" <&3 >/dev/null 2>&1 &
watch=$!
exec 3<&-
wait "$pid"
code=$?
kill -s KILL -- -"$watch" "$watch" 2>/dev/null
kill -s KILL -- -"$pid" 2>/dev/null`

// wslTrialCopies is de map in WSL met de kopieën van wslCopy, onder de cache van de gebruiker en
// niet onder /tmp: dat is in sommige distributies een tmpfs, in het geheugen, en een kopie met
// node_modules erin is honderden megabytes.
const wslTrialCopies = `${XDG_CACHE_HOME:-$HOME/.cache}/git-client-mx/trials`

// wslCopy kopieert de map waarin wslEnter ging naar een nieuwe map onder wslTrialCopies en gaat
// daarheen; copy is dan die map. Regel voor regel:
//
//  1. Kopieën ouder dan staleTrialAge weghalen: die liet een eerder proces staan dat stopte voor
//     wslRemoveCopy. Een lopende proef is nooit zo oud (zie staleTrialAge), ook niet die van een
//     andere repository of van de servermodus, die dezelfde map delen.
//  2. Eerst de mappen, dan de bestanden met tot 16 cp's tegelijk: op 9P wacht elk bestand op een
//     rondreis naar Windows, en zo overlappen die. Na elkaar kost dezelfde checkout vijf keer zo
//     lang. cp -p houdt de rechten en tijden zoals WSL ze op /mnt/c ziet.
//  3. Lukt dat niet, bijvoorbeeld omdat de schijf vol is of xargs geen -P kent, dan draait het
//     commando zoals vroeger op /mnt/c, met een regel in de uitvoer: trager, maar dezelfde test.
var wslCopy = `copy= base="` + wslTrialCopies + `"
mkdir -p -- "$base" 2>/dev/null && find "$base" -mindepth 1 -maxdepth 1 ! -name '` + persistentTrialPrefix + `*' -mmin +` + strconv.Itoa(int(staleTrialAge/time.Minute)) + ` -exec rm -rf -- {} + 2>/dev/null
copy=$(mktemp -d "$base/XXXXXXXX" 2>/dev/null) || copy=
if [ -n "$copy" ] && find . -type d -print0 | xargs -0 sh -c 'cd -- "$0" && mkdir -p -- "$@"' "$copy" && find . ! -type d -print0 | xargs -0 -n 32 -P 16 sh -c 'for f do cp -p -- "$f" "$0/$f" || exit 1; done' "$copy" && cd -- "$copy"; then :; else
  [ -n "$copy" ] && rm -rf -- "$copy"; copy=
  printf 'git-client-mx: could not copy the trial checkout to the Linux file system; the tests run on %s instead, which is slower\n' "$2" >&2
fi`

// wslRemoveCopy haalt de kopie van wslCopy weg, als die er is. Wat het commando nog liet draaien,
// is net gestopt (wslRun); schrijft dat er toch nog in, dan lukt het de tweede keer, en anders
// ruimt de volgende proef de rest op.
const wslRemoveCopy = `if [ -n "$copy" ]; then cd / && { rm -rf -- "$copy" 2>/dev/null || { sleep 1; rm -rf -- "$copy" 2>/dev/null; }; }; fi`

// wslPath is het pad in WSL van de Windows-map dir: C:\Users\x wordt /mnt/c/Users/x, zoals WSL de
// schijven standaard koppelt. Een netwerkpad (\\server\share) en een map in WSL zelf (\\wsl$\...)
// hebben er zo geen; dan een fout. Alleen tekst: het werkt op elk systeem, zonder WSL.
func wslPath(dir string) (string, error) {
	slashed := strings.TrimPrefix(strings.ReplaceAll(dir, `\`, "/"), "//?/")
	if len(slashed) < 3 || slashed[1] != ':' || slashed[2] != '/' || !isDriveLetter(slashed[0]) {
		return "", fmt.Errorf("the folder %s has no path in WSL: only folders on a drive letter do", dir)
	}

	linux := "/mnt/" + strings.ToLower(slashed[:1]) + path.Clean(slashed[2:])

	return strings.TrimSuffix(linux, "/"), nil
}

func isDriveLetter(c byte) bool {
	return ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}

// parseWSLList leest de namen uit `wsl.exe --list --quiet`, in de volgorde van WSL.
func parseWSLList(data []byte) []string {
	names := []string{}
	for line := range strings.SplitSeq(wslText(data), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}

	return names
}

// wslText is uitvoer van wsl.exe als tekst. Zonder WSL_UTF8=1 schrijft wsl.exe zijn eigen
// meldingen en lijsten in UTF-16LE (met nul-bytes tussen de letters); desktop.RunWSL zet die
// variabele, maar een oudere WSL kent hem niet.
func wslText(data []byte) string {
	data = bytes.TrimPrefix(data, []byte{0xFF, 0xFE})
	if len(data) < 2 || bytes.IndexByte(data, 0) < 0 {
		return strings.ToValidUTF8(string(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})), "")
	}

	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = uint16(data[2*i]) | uint16(data[2*i+1])<<8
	}

	return strings.ReplaceAll(string(utf16.Decode(units)), "\x00", "")
}
