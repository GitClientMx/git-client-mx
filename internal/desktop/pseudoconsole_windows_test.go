package desktop

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// pseudoConsoleChild staat in de omgeving van het kind dat de tests van PseudoConsole starten.
const pseudoConsoleChild = "GIT_CLIENT_MX_PSEUDOCONSOLE_CHILD"

// TestPseudoConsoleChild is het kind van de tests hieronder. Het meldt of stdin, stdout en stderr
// de console zijn en hoe groot die is, leest een regel, zegt wat het las en stopt met exitcode 7.
// Onder go test is de stdout van de ouder een pipe: erft het kind die, dan komt er in de
// pseudoconsole niets aan.
func TestPseudoConsoleChild(t *testing.T) {
	if os.Getenv(pseudoConsoleChild) == "" {
		t.Skip("alleen als kind in een pseudoconsole")
	}

	for name, handle := range map[string]windows.Handle{"stdin": windows.Stdin, "stdout": windows.Stdout, "stderr": windows.Stderr} {
		var mode uint32
		if err := windows.GetConsoleMode(handle, &mode); err != nil {
			fmt.Printf("noconsole:%s\r\n", name)
		}
	}
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Stdout, &info); err == nil {
		fmt.Printf("size:%dx%d\r\n", info.Window.Right-info.Window.Left+1, info.Window.Bottom-info.Window.Top+1)
	}
	fmt.Print("ready\r\n")

	line, _ := bufio.NewReader(os.Stdin).ReadString('\n') //nolint:errcheck // Een lege regel is ook een antwoord.
	fmt.Printf("got:%s\r\n", strings.TrimSpace(line))
	os.Exit(7)
}

// startChild start TestPseudoConsoleChild in een pseudoconsole van 90 bij 20.
func startChild(t *testing.T) *PseudoConsole {
	t.Helper()

	test, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(pseudoConsoleChild, "1")

	console, err := startPseudoConsole(t.TempDir(), 90, 20, test, "-test.run=^TestPseudoConsoleChild$")
	if err != nil {
		t.Fatal(err)
	}

	return console
}

// pump leest alles wat console schrijft, tot io.EOF, en geeft het door over een kanaal.
func pump(console *PseudoConsole) (<-chan []byte, <-chan struct{}) {
	chunks := make(chan []byte, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := console.Read(buf)
			if n > 0 {
				chunks <- bytes.Clone(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()

	return chunks, done
}

// waitFor leest uit chunks tot de uitvoer tot nu toe want bevat.
func waitFor(t *testing.T, chunks <-chan []byte, seen *strings.Builder, want string) {
	t.Helper()

	deadline := time.After(20 * time.Second)
	for !strings.Contains(seen.String(), want) {
		select {
		case chunk := <-chunks:
			seen.Write(chunk)
		case <-deadline:
			t.Fatalf("%q kwam niet in de pseudoconsole; wel: %q", want, seen.String())
		}
	}
}

func TestPseudoConsole(t *testing.T) {
	console := startChild(t)
	if console.PID() <= 0 || console.Started().IsZero() {
		t.Errorf("PID %d, Started %v: hoort een lopend proces te zijn", console.PID(), console.Started())
	}
	if !Running(console.PID(), console.Started()) {
		t.Error("Running hoort het programma in de pseudoconsole te zien")
	}
	chunks, done := pump(console)

	var seen strings.Builder
	waitFor(t, chunks, &seen, "ready")
	if strings.Contains(seen.String(), "noconsole:") {
		t.Errorf("het kind heeft niet overal de pseudoconsole: %q", seen.String())
	}
	if !strings.Contains(seen.String(), "size:90x20") {
		t.Errorf("de console hoort 90 bij 20 te zijn: %q", seen.String())
	}

	if err := console.Resize(100, 30); err != nil {
		t.Errorf("Resize: %v", err)
	}
	if _, err := console.Write([]byte("hallo\r")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, chunks, &seen, "got:hallo")

	if code := console.Wait(); code != 7 {
		t.Errorf("exitcode %d, hoort 7 te zijn", code)
	}
	console.Close()
	console.Close() // Mag vaker.

	// Na Close komt de rest van de uitvoer, en dan io.EOF.
	go func() {
		for range chunks { //nolint:revive // Leeglezen, zodat pump niet blijft hangen.
		}
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("Read gaf na Close geen io.EOF")
	}
	if _, err := console.Read(make([]byte, 16)); err == nil {
		t.Error("Read hoort na io.EOF een fout te geven")
	}
}

func TestPseudoConsoleKill(t *testing.T) {
	console := startChild(t)
	chunks, done := pump(console)
	var seen strings.Builder
	waitFor(t, chunks, &seen, "ready")

	// Het kind wacht op een regel die niet komt.
	if err := console.Kill(); err != nil {
		t.Fatal(err)
	}
	if code := console.Wait(); code != 1 {
		t.Errorf("exitcode %d na Kill, hoort 1 te zijn", code)
	}
	if Running(console.PID(), console.Started()) {
		t.Error("na Kill hoort het programma niet meer te lopen")
	}
	console.Close()
	go func() {
		_, _ = io.Copy(io.Discard, chanReader(chunks)) //nolint:errcheck // Leeglezen.
	}()
	<-done
}

func TestConsoleSize(t *testing.T) {
	for _, size := range [][2]int{{0, 10}, {10, 0}, {-1, 5}, {maxConsoleSide + 1, 10}} {
		if _, err := consoleSize(size[0], size[1]); err == nil {
			t.Errorf("consoleSize(%d, %d) hoort te weigeren", size[0], size[1])
		}
	}
	if got, err := consoleSize(120, 30); err != nil || got.X != 120 || got.Y != 30 {
		t.Errorf("consoleSize(120, 30) = %v, %v", got, err)
	}
}

// chanReader leest uit een kanaal met stukken, tot het dicht is.
type chanReader <-chan []byte

func (c chanReader) Read(b []byte) (int, error) {
	chunk, ok := <-c
	if !ok {
		return 0, io.EOF
	}

	return copy(b, chunk), nil
}
