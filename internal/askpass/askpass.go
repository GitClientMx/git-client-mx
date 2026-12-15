// Package askpass laat de app antwoord geven als git (of ssh) om een gebruikersnaam, wachtwoord
// of passphrase vraagt.
//
// git roept daarvoor het programma in GIT_ASKPASS aan, met de vraag als argument, en leest het
// antwoord van stdout. Dat programma is de app-binary zelf: Env zet de variabelen zo dat git hem
// aanroept, en main start dan RunClient in plaats van de app. De client vraagt het antwoord via
// een lokale TCP-verbinding aan de draaiende app, die de vraag in een dialoog toont.
//
// De verbinding luistert alleen op 127.0.0.1 en vraagt een geheim token dat alleen in de omgeving
// van git-processen van deze app staat.
package askpass

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

// Omgevingsvariabelen waarmee de client de server vindt.
const (
	AddrEnv  = "GIT_CLIENT_MX_ASKPASS_ADDR"
	TokenEnv = "GIT_CLIENT_MX_ASKPASS_TOKEN"
)

// Timeout is hoe lang een vraag openstaat voordat hij als geannuleerd geldt.
const Timeout = 5 * time.Minute

// Request is een vraag van git.
type Request struct {
	// Prompt is de vraag zoals git of ssh hem stelt, zoals "Password for 'https://...': ".
	Prompt string
	// Secret betekent dat het antwoord niet zichtbaar getypt hoort te worden.
	Secret bool
}

// Prompter toont een vraag aan de gebruiker en geeft het antwoord; ok is onwaar bij annuleren.
type Prompter func(ctx context.Context, req Request) (answer string, ok bool)

type wireRequest struct {
	Token  string `json:"token"`
	Prompt string `json:"prompt"`
}

type wireResponse struct {
	OK     bool   `json:"ok"`
	Answer string `json:"answer"`
}

// Server beantwoordt vragen van askpass-clients.
type Server struct {
	listener net.Listener
	token    string
	prompt   Prompter
}

// Start opent een server op een vrije poort op 127.0.0.1.
func Start(prompt Prompter) (*Server, error) {
	var config net.ListenConfig
	listener, err := config.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		listener.Close() //nolint:errcheck,gosec // De fout van rand is de fout die telt.
		return nil, err
	}

	s := &Server{listener: listener, token: hex.EncodeToString(secret), prompt: prompt}
	go s.serve()

	return s, nil
}

// Close stopt de server.
func (s *Server) Close() error {
	return s.listener.Close()
}

// Env geeft de omgevingsvariabelen die git en ssh naar executable laten vragen.
func (s *Server) Env(executable string) []string {
	return []string{
		"GIT_ASKPASS=" + executable,
		"SSH_ASKPASS=" + executable,
		// Zonder dit gebruikt OpenSSH askpass alleen als er een DISPLAY is, en dat is er op
		// Windows nooit.
		"SSH_ASKPASS_REQUIRE=force",
		AddrEnv + "=" + s.listener.Addr().String(),
		TokenEnv + "=" + s.token,
	}
}

func (s *Server) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *Server) handle(conn net.Conn) {
	defer conn.Close() //nolint:errcheck // Bij opruimen valt er niets meer te doen.

	// Het verzoek moet er snel zijn; het antwoord mag zo lang duren als de gebruiker nodig heeft.
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))

	var req wireRequest
	if err := json.NewDecoder(io.LimitReader(conn, 64<<10)).Decode(&req); err != nil {
		return
	}
	// In vaste tijd: de lengte van het token is bekend, de inhoud niet.
	if subtle.ConstantTimeCompare([]byte(req.Token), []byte(s.token)) != 1 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()

	answer, ok := s.prompt(ctx, Request{Prompt: req.Prompt, Secret: IsSecret(req.Prompt)})
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_ = json.NewEncoder(conn).Encode(wireResponse{OK: ok, Answer: answer})
}

// IsSecret zegt of een vraag om iets geheims gaat, zoals een wachtwoord of passphrase.
// Een gebruikersnaam of een ja/nee-vraag over een host-sleutel is dat niet.
func IsSecret(prompt string) bool {
	lower := strings.ToLower(prompt)
	for _, word := range []string{"password", "passphrase", "wachtwoord", "pin", "token"} {
		if strings.Contains(lower, word) {
			return true
		}
	}

	return false
}

// ClientMode zegt of dit proces als askpass-client gestart is.
func ClientMode() bool {
	return os.Getenv(AddrEnv) != "" && os.Getenv(TokenEnv) != ""
}

// RunClient vraagt het antwoord op prompt aan de server en schrijft het naar stdout. De exitcode
// is 0 als er een antwoord is, en 1 bij annuleren of een fout; git breekt dan af.
func RunClient(args []string, stdout, stderr io.Writer) int {
	prompt := strings.Join(args, " ")

	answer, ok, err := ask(os.Getenv(AddrEnv), os.Getenv(TokenEnv), prompt)
	if err != nil {
		fmt.Fprintln(stderr, "git-client-mx askpass:", err) //nolint:errcheck // Naar stderr; mislukt dat, dan is er niemand om het te vertellen.
		return 1
	}
	if !ok {
		return 1
	}

	fmt.Fprintln(stdout, answer) //nolint:errcheck // Zie hierboven.

	return 0
}

func ask(addr, token, prompt string) (string, bool, error) {
	// Alleen naar de eigen machine; een adres van elders in de omgeving is verdacht.
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		return "", false, errors.New("invalid server address")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", false, err
	}
	defer conn.Close() //nolint:errcheck // Bij opruimen valt er niets meer te doen.

	if err := json.NewEncoder(conn).Encode(wireRequest{Token: token, Prompt: prompt}); err != nil {
		return "", false, err
	}

	_ = conn.SetReadDeadline(time.Now().Add(Timeout + time.Minute))

	var resp wireResponse
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&resp); err != nil {
		return "", false, err
	}

	return resp.Answer, resp.OK, nil
}
