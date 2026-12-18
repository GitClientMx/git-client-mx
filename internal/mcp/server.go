package mcp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"git-client-mx/internal/events"
)

const (
	// Path is het enige pad van het endpoint.
	Path = "/mcp"
	// MinPort is de laagste poort die de gebruiker kan kiezen; daaronder zijn ze voor diensten van
	// het systeem.
	MinPort = 1024
	// MaxPort is de hoogste poort.
	MaxPort = 65535
	// maxBody: een bericht van een client is een naam en een paar argumenten (een commitbericht).
	maxBody = 1 << 20
	// De tijden van de HTTP-server. Een actie wacht tot de gebruiker hem bevestigt (hooguit
	// confirmTimeout) en een push of pull kan daarna nog even duren.
	readHeaderTimeout = 10 * time.Second
	readTimeout       = time.Minute
	writeTimeout      = 15 * time.Minute
	idleTimeout       = 3 * time.Minute
	// unauthorizedEvery: verzoeken zonder geldig token komen hooguit zo vaak als één regel in het log.
	unauthorizedEvery = time.Minute
)

// Waarom het endpoint niet luistert; de frontend maakt er tekst van.
const (
	// ProblemPortInUse: een ander programma heeft de poort, of Windows houdt hem vrij.
	ProblemPortInUse = "portInUse"
	// ProblemToken: het token is niet te bewaren (een kluis van een ander Windows-account, of kapot).
	ProblemToken = "token"
	// ProblemOther: iets anders; Detail zegt wat.
	ProblemOther = "other"
)

// Fouten van Windows bij het luisteren: de poort is bezet, of valt in een blok dat Windows (of
// WSL, of Hyper-V) gereserveerd heeft.
const (
	wsaeaddrinuse syscall.Errno = 10048
	wsaeacces     syscall.Errno = 10013
)

// LastCall is de data van events.NameMCPActivity; het type staat bij de events.
type LastCall = events.LastCall

// Status is de stand van het endpoint.
type Status struct {
	Enabled bool
	Running bool
	Port    int
	// Problem is waarom het endpoint aan staat maar niet luistert (Problem…); Detail is de fout
	// zelf, in het Engels.
	Problem  string
	Detail   string
	LastCall *LastCall
}

// Server is het endpoint: HTTP op 127.0.0.1, één pad (Path): POST met één JSON-RPC-bericht, en GET voor de stroom met meldingen
// (subscriptions.go). Alleen zolang de app draait, en uit tot de gebruiker hem aanzet.
//
//   - Alleen deze computer: de server luistert op 127.0.0.1, en de kop Host moet 127.0.0.1 of
//     localhost met de eigen poort zijn, tegen DNS-rebinding (een website laat een eigen naam naar
//     127.0.0.1 wijzen).
//   - Geen browser: een verzoek met een kop Origin wordt geweigerd. Een MCP-client stuurt die niet,
//     een webpagina altijd.
//   - Een token: Authorization: Bearer …, in vaste tijd vergeleken. Het gedeelde token, of het eigen token van een client die de
//     gebruiker vertrouwt (client_tokens.go); welk van de twee het was, gaat mee naar de tools (Incoming.Holder).
//   - Hooguit 1 MB per verzoek, en voor een POST alleen application/json.
//
// Gaat de client weg of het endpoint uit, dan breekt een lopende tool af (de context van het
// verzoek), ook een die op bevestiging wacht.
type Server struct {
	protocol *Protocol
	// token geeft het bewaarde token, of maakt er een; een fout houdt het endpoint uit. Elk verzoek
	// vraagt het opnieuw, zodat na vernieuwen het oude meteen niet meer werkt.
	token func() (string, error)
	// clientTokens geeft de eigen tokens van clients, op naam (Endpoint.clientTokens); nil: alleen het gedeelde token.
	clientTokens func() map[string]string
	onRecord     func(LastCall)
	now          func() time.Time
	// pingEvery en coalesce zijn de tijden van een stroom (zie subscriptions.go); in de tests korter.
	pingEvery time.Duration
	coalesce  time.Duration

	// lifecycle houdt aan, uit en een andere poort na elkaar; mu beschermt de velden eronder.
	lifecycle sync.Mutex
	mu        sync.Mutex
	server    *http.Server
	cancel    context.CancelFunc
	listening int
	enabled   bool
	port      int
	problem   string
	detail    string
	last      *LastCall
	refused   int
	refusedAt time.Time
}

// NewServer maakt het endpoint, nog uit. onRecord hoort elke aanroep van een tool (mag nil zijn).
func NewServer(tools Toolset, version string, token func() (string, error), onRecord func(LastCall)) *Server {
	server := &Server{token: token, onRecord: onRecord, now: time.Now, pingEvery: streamPingEvery, coalesce: streamCoalesce}
	server.protocol = NewProtocol(tools, version, server.record)

	return server
}

// URL is het adres van het endpoint op port.
func URL(port int) string {
	return "http://127.0.0.1:" + strconv.Itoa(port) + Path
}

// Status is de stand nu.
func (s *Server) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()

	status := Status{Enabled: s.enabled, Running: s.server != nil, Port: s.port, Problem: s.problem, Detail: s.detail}
	if s.last != nil {
		last := *s.last
		status.LastCall = &last
	}

	return status
}

// Apply zet het endpoint zoals de instellingen zeggen: aan, uit, of op een andere poort.
func (s *Server) Apply(enabled bool, port int) Status {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()

	s.mu.Lock()
	s.enabled, s.port = enabled, port
	same := s.server != nil && s.listening == port
	s.mu.Unlock()

	if !enabled {
		s.close()
		s.fail("", "")

		return s.Status()
	}
	if same {
		return s.Status()
	}

	s.close()

	if _, err := s.token(); err != nil {
		s.fail(ProblemToken, err.Error())

		return s.Status()
	}

	var config net.ListenConfig
	listener, err := config.Listen(context.Background(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		slog.Warn("MCP endpoint cannot listen", "port", port, "err", err)
		s.fail(problemOf(err), err.Error())

		return s.Status()
	}

	base, cancel := context.WithCancel(context.Background())
	server := &http.Server{
		Handler:           s.Handler(port),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		BaseContext:       func(net.Listener) context.Context { return base },
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}

	s.mu.Lock()
	s.server, s.cancel, s.listening = server, cancel, port
	s.problem, s.detail = "", ""
	s.mu.Unlock()

	go func() {
		err := server.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Warn("MCP endpoint stopped", "err", err)

			s.mu.Lock()
			if s.server == server {
				s.server, s.listening = nil, 0
				s.problem, s.detail = ProblemOther, err.Error()
			}
			s.mu.Unlock()
		}
	}()

	slog.Info("MCP endpoint listening", "url", URL(port))

	return s.Status()
}

// Stop zet het endpoint uit, voor het afsluiten van de app; lopende tools breken af.
func (s *Server) Stop() {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()

	s.close()
}

func (s *Server) close() {
	s.mu.Lock()
	server, cancel := s.server, s.cancel
	s.server, s.cancel, s.listening = nil, nil, 0
	s.mu.Unlock()

	if server == nil {
		return
	}

	cancel()
	_ = server.Close()

	slog.Info("MCP endpoint stopped")
}

func (s *Server) fail(problem, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.problem, s.detail = problem, detail
}

// secretFor is het token waarmee een verzoek met de kop header vergeleken wordt, en van welke client het is: het eigen token van een
// client als de kop dat draagt, anders het gedeelde token, zonder houder. Elk token wordt in vaste tijd vergeleken, en altijd allemaal.
func (s *Server) secretFor(header string) (secret, holder string) {
	secret = s.currentSecret()
	if s.clientTokens == nil {
		return secret, ""
	}

	for name, token := range s.clientTokens() {
		if Matches(header, token) {
			secret, holder = token, name
		}
	}

	return secret, holder
}

// accepts zegt of secret nog een geldig token is: een stroom die erop werd toegelaten, stopt als het vernieuwd of ingetrokken is.
func (s *Server) accepts(secret string) bool {
	if secret == "" {
		return false
	}
	if secret == s.currentSecret() {
		return true
	}
	if s.clientTokens == nil {
		return false
	}

	for _, token := range s.clientTokens() {
		if token == secret {
			return true
		}
	}

	return false
}

// currentSecret is het token nu; zonder (een kluis die niet te lezen is) past geen enkel verzoek.
func (s *Server) currentSecret() string {
	token, err := s.token()
	if err != nil {
		return ""
	}

	return token
}

// record legt een aanroep vast, voor Instellingen en het log van de app; zonder argumenten, want
// daar kan iets in staan wat niet in een log hoort.
func (s *Server) record(call CallInfo) {
	client := call.Client
	if client == "" {
		client = "unknown"
	}
	slog.Info("MCP call", "tool", call.Tool, "client", client, "failed", call.Failed, "took", call.Took.Round(time.Millisecond))

	last := LastCall{At: s.now().UTC(), Tool: call.Tool, Client: call.Client, Failed: call.Failed}

	s.mu.Lock()
	s.last = &last
	s.mu.Unlock()

	if s.onRecord != nil {
		s.onRecord(last)
	}
}

// noteRefused telt verzoeken zonder geldig token, en schrijft hooguit één regel per minuut: een
// programma dat blijft proberen, vult het log niet.
func (s *Server) noteRefused(port int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refused++
	if now := s.now(); now.Sub(s.refusedAt) >= unauthorizedEvery {
		slog.Warn("MCP requests without a valid token", "count", s.refused, "port", port)
		s.refused, s.refusedAt = 0, now
	}
}

// Handler is de HTTP-kant van het endpoint op port; Apply gebruikt hem, de tests ook.
func (s *Server) Handler(port int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		// Eén keer lezen: een stroom moet vergelijken met het token waarop hij is toegelaten.
		secret, holder := s.secretFor(r.Header.Get("Authorization"))
		switch status := Check(r, port, secret); status {
		case 0:
		case http.StatusUnauthorized:
			s.noteRefused(port)
			writeJSON(w, status, errorBody(nil, codeUnauthorized, "Unauthorized"))

			return
		case http.StatusMethodNotAllowed:
			w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
			w.WriteHeader(status)

			return
		case http.StatusBadRequest:
			// Alleen een MCP-Protocol-Version die het endpoint niet kent, geeft 400 in Check: zeg welke het wel kent.
			writeJSON(w, status, UnsupportedVersion(nil, r.Header.Get("MCP-Protocol-Version")))

			return
		default:
			w.WriteHeader(status)

			return
		}

		if r.Method == http.MethodGet {
			s.serveStream(w, r, secret)

			return
		}

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
			} else {
				w.WriteHeader(http.StatusBadRequest)
			}

			return
		}

		// Kan de client een stroom lezen, dan mag een tool de gebruiker in de client iets vragen (legacy_elicit.go).
		ctx := r.Context()
		var stream *replyStream
		if acceptsEventStream(r.Header.Get("Accept")) {
			stream = newReplyStream(w)
			ctx = WithReplyStream(ctx, stream)
		}

		reply := s.protocol.HandleIncoming(ctx, body, Incoming{
			Session: r.Header.Get("Mcp-Session-Id"),
			Version: r.Header.Get("MCP-Protocol-Version"),
			Method:  r.Header.Get("Mcp-Method"),
			Name:    r.Header.Get("Mcp-Name"),
			Holder:  holder,
		})

		switch {
		case reply.Listen != nil:
			s.serveListen(w, r, secret, reply.Listen)
		case stream != nil && stream.Started():
			// Er ging al een vraag over de stroom: het antwoord gaat erachteraan.
			stream.Send(reply.Body)
		case reply.Body == nil:
			w.WriteHeader(http.StatusAccepted)
		default:
			if reply.Session != "" {
				w.Header().Set("Mcp-Session-Id", reply.Session)
			}
			status := http.StatusOK
			if reply.BadRequest {
				status = http.StatusBadRequest
			}
			if reply.Status != 0 {
				status = reply.Status
			}
			writeJSON(w, status, reply.Body)
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// Check zegt met welke HTTP-status een verzoek geweigerd wordt, of 0 als het door mag. Eerst wat
// niets geheims vraagt (pad, methode, host, origin), dan het token, dan de vorm.
func Check(r *http.Request, port int, token string) int {
	if r.URL.Path != Path {
		return http.StatusNotFound
	}

	// POST voor een bericht en GET voor de stroom met meldingen. Geen DELETE van een sessie: een sessie
	// verloopt vanzelf, en de client hoeft haar niet te beëindigen.
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		return http.StatusMethodNotAllowed
	}

	if host := strings.ToLower(r.Host); host != "127.0.0.1:"+strconv.Itoa(port) && host != "localhost:"+strconv.Itoa(port) {
		return http.StatusForbidden
	}
	if _, browser := r.Header["Origin"]; browser {
		return http.StatusForbidden
	}
	if !Matches(r.Header.Get("Authorization"), token) {
		return http.StatusUnauthorized
	}
	if r.Method == http.MethodPost {
		if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
			return http.StatusUnsupportedMediaType
		}
	}
	if version := r.Header.Get("Mcp-Protocol-Version"); version != "" && version != ModernVersion && !slices.Contains(Versions, version) {
		return http.StatusBadRequest
	}

	return 0
}

// tokenPattern is de vorm van NewToken: 32 bytes in base64url zonder opvulling.
var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// NewToken is een nieuw token: 32 willekeurige bytes.
func NewToken() string {
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}

	return base64.RawURLEncoding.EncodeToString(data)
}

// ValidToken zegt of een bewaard token de vorm van NewToken heeft; anders maakt de app een nieuw.
func ValidToken(token string) bool {
	return tokenPattern.MatchString(token)
}

// Matches zegt of de kop Authorization dit token draagt, in vaste tijd. Een leeg token past nooit.
func Matches(header, token string) bool {
	given, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || token == "" {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(given), []byte(token)) == 1
}

// problemOf: een bezette of gereserveerde poort, of iets anders.
func problemOf(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) && (errno == syscall.EADDRINUSE || errno == wsaeaddrinuse || errno == wsaeacces) {
		return ProblemPortInUse
	}

	return ProblemOther
}

// ValidPort zegt of de gebruiker deze poort kan kiezen.
func ValidPort(port int) error {
	if port < MinPort || port > MaxPort {
		return fmt.Errorf("the port must be between %d and %d", MinPort, MaxPort)
	}

	return nil
}
