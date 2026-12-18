package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
)

// Vragen in de client volgens 2025-06-18 tot 2025-11-25 (zie elicit.go): het antwoord op een POST met tools/call wordt een SSE-stroom
// zodra de tool iets vraagt. Daarop gaat elicitation/create; de client antwoordt in een eigen POST met hetzelfde Mcp-Session-Id, en
// HandleIncoming geeft dat antwoord door (deliverAnswer). Aan het eind gaat het antwoord op tools/call over dezelfde stroom.

// replyStream is het antwoord op één POST. Het begint pas als stroom bij het eerste bericht dat niet het antwoord zelf is; tot dan kan
// de server gewoon JSON sturen.
type replyStream struct {
	mu         sync.Mutex
	w          http.ResponseWriter
	controller *http.ResponseController
	started    bool
	broken     bool
}

func newReplyStream(w http.ResponseWriter) *replyStream {
	return &replyStream{w: w, controller: http.NewResponseController(w)}
}

// Started zegt of het antwoord een stroom geworden is.
func (s *replyStream) Started() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.started
}

// Send stuurt message als bericht op de stroom, en opent die zo nodig; onwaar als dat niet lukt.
func (s *replyStream) Send(message []byte) bool {
	return s.write("event: message\ndata: " + string(message) + "\n\n")
}

// ping houdt de stroom open terwijl de gebruiker nadenkt; alleen op een stroom die al loopt.
func (s *replyStream) ping() bool {
	if !s.Started() {
		return true
	}

	return s.write(": ping\n\n")
}

func (s *replyStream) write(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.broken {
		return false
	}
	if !s.started {
		s.w.Header().Set("Content-Type", "text/event-stream")
		s.w.Header().Set("X-Accel-Buffering", "no")
		s.w.WriteHeader(http.StatusOK)
		s.started = true
	}

	// De WriteTimeout van de server geldt voor het hele antwoord; per bericht een eigen limiet, zoals bij de GET-stroom.
	_ = s.controller.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
	if _, err := io.WriteString(s.w, text); err != nil || s.controller.Flush() != nil {
		s.broken = true

		return false
	}

	return true
}

type replyStreamKey struct{}

// WithReplyStream geeft ctx met het antwoord van de POST, zodat een tool de gebruiker in de client kan vragen.
func WithReplyStream(ctx context.Context, stream *replyStream) context.Context {
	return context.WithValue(ctx, replyStreamKey{}, stream)
}

func replyStreamOf(ctx context.Context) *replyStream {
	stream, _ := ctx.Value(replyStreamKey{}).(*replyStream)

	return stream
}

// awaitedAnswer is een vraag aan de client die op zijn antwoord wacht.
type awaitedAnswer struct {
	session string
	answer  chan request
}

// withSessionAsker geeft ctx met een sessionAsker als de sessie zei dat ze kan vragen en het antwoord een stroom kan worden.
func (p *Protocol) withSessionAsker(ctx context.Context, sessionID string) context.Context {
	stream := replyStreamOf(ctx)
	if stream == nil || sessionID == "" {
		return ctx
	}

	p.mu.Lock()
	known, ok := p.sessions[sessionID]
	p.mu.Unlock()

	if !ok || !known.elicit {
		return ctx
	}

	return withAsker(ctx, &sessionAsker{protocol: p, session: sessionID, stream: stream})
}

// deliverAnswer geeft een antwoord van de client door aan de vraag die erop wacht; een antwoord uit een andere sessie, of op een vraag
// die er niet (meer) is, telt niet.
func (p *Protocol) deliverAnswer(sessionID string, message request) {
	var id string
	if json.Unmarshal(message.ID, &id) != nil {
		return
	}

	p.mu.Lock()
	awaited, ok := p.answers[id]
	if ok && awaited.session == sessionID {
		delete(p.answers, id)
	}
	p.mu.Unlock()

	if ok && awaited.session == sessionID {
		awaited.answer <- message
	}
}

// sessionAsker vraagt de gebruiker in de client over de stroom van de POST.
type sessionAsker struct {
	protocol *Protocol
	session  string
	stream   *replyStream
	// pingEvery is streamPingEvery, in de tests korter.
	pingEvery time.Duration
}

func (a *sessionAsker) ask(ctx context.Context, message string) (string, error) {
	p := a.protocol
	id := "gitmx-ask-" + randomHex(8)
	answer := make(chan request, 1)

	p.mu.Lock()
	p.answers[id] = awaitedAnswer{session: a.session, answer: answer}
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		delete(p.answers, id)
		p.mu.Unlock()
	}()

	question := encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": "elicitation/create", "params": askParams(message)})
	if !a.stream.Send(question) {
		return "", errCannotAsk
	}

	every := a.pingEvery
	if every <= 0 {
		every = streamPingEvery
	}
	ping := time.NewTicker(every)
	defer ping.Stop()

	for {
		select {
		case reply := <-answer:
			if len(bytes.TrimSpace(reply.Error)) > 0 && !bytes.Equal(bytes.TrimSpace(reply.Error), []byte("null")) {
				// De client kan het toch niet (of wil niet met dit formulier): de app vraagt het.
				return "", errCannotAsk
			}

			return askAction(reply.Result), nil
		case <-ping.C:
			if !a.stream.ping() {
				return "", errCannotAsk
			}
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}
