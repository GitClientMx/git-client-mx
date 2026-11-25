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
// dezelfde tijdelijke map als anders. De app start wsl.exe met wslScript, dat in WSL naar die map
// gaat (wslPath vertaalt C:\... naar /mnt/c/...) en daar het commando draait in een login-shell,
// met een lege globale git-config: die van WSL kan naar de Credential Manager van Windows wijzen.
// Ontbreekt WSL of de gekozen distributie, dan zegt de wachtrij dat; hij valt nooit stil terug op
// cmd.exe.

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
	if !environment.WSL {
		environment = settings.TestEnvironment{}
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
	if current, err := store.TestEnvironment(rq.main); err == nil && current == environment {
		return nil
	}
	if err := store.SetTestEnvironment(rq.main, environment); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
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

// runIn draait command in dir: in de shell van de app, of in WSL als environment dat zegt.
func (q *MergeQueue) runIn(ctx context.Context, environment settings.TestEnvironment, dir, command string, out io.Writer) (int, error) {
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

	code, err := q.wsl(ctx, wslArgs(environment.Distro, linux, dir, command), out)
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
	var args []string
	if distro != "" {
		args = append(args, "--distribution", distro)
	}

	return append(args, "--exec", "sh", "-c", wslScript, "git-client-mx", linux, windows, command)
}

// wslScript draait in WSL met sh; $1 is de map in WSL, $2 dezelfde map met zijn Windows-pad en $3
// het testcommando. Regel voor regel:
//
//  1. Naar de map. Koppelt WSL de schijven niet onder /mnt (automount.root in /etc/wsl.conf), dan
//     vertaalt wslpath het Windows-pad; lukt ook dat niet, dan exitcode 126 met een melding.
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
const wslScript = `cd -- "$1" 2>/dev/null || { d=$(wslpath -u "$2" 2>/dev/null) && [ -n "$d" ] && cd -- "$d"; } || { echo "git-client-mx: WSL cannot reach the trial checkout $2" >&2; exit 126; }
exec 3<&0
setsid sh -lc 'cd -- "$1" && export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CEILING_DIRECTORIES="$1" CI=true && eval "$2"' git-client-mx "$PWD" "$3" </dev/null &
pid=$!
setsid sh -c 'cat >/dev/null 2>&1; kill -s KILL -- -"$1" "$1" 2>/dev/null' git-client-mx "$pid" <&3 >/dev/null 2>&1 &
watch=$!
exec 3<&-
wait "$pid"
code=$?
kill -s KILL -- -"$watch" "$watch" 2>/dev/null
kill -s KILL -- -"$pid" 2>/dev/null
exit "$code"`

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
