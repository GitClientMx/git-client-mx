package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"

	"git-client-mx/internal/askpass"
)

// EventAskpass vraagt de frontend om een antwoord voor git; de data is een AskpassRequest.
const EventAskpass = "askpass:request"

// AskpassRequest is een vraag van git of ssh aan de gebruiker.
type AskpassRequest struct {
	// ID hoort terug te komen in AskpassService.Answer.
	ID     string `json:"id"`
	Prompt string `json:"prompt"`
	// Secret betekent: verberg wat de gebruiker typt.
	Secret bool `json:"secret"`
}

type askpassAnswer struct {
	answer string
	ok     bool
}

// AskpassBroker brengt een vraag van de askpass-server naar de frontend en wacht op het antwoord.
// Hij is geen Wails-service: Prompt hoort niet vanuit de frontend aangeroepen te worden.
type AskpassBroker struct {
	notifier Notifier

	mu      sync.Mutex
	pending map[string]chan askpassAnswer
}

// NewAskpassBroker maakt een AskpassBroker.
func NewAskpassBroker(notifier Notifier) *AskpassBroker {
	return &AskpassBroker{notifier: notifierOrSilent(notifier), pending: map[string]chan askpassAnswer{}}
}

// Prompt stuurt de vraag naar de frontend en wacht op het antwoord, tot ctx afloopt. Zonder
// antwoord is ok onwaar, en dan breekt git af.
func (b *AskpassBroker) Prompt(ctx context.Context, req askpass.Request) (string, bool) {
	id := newID()
	answers := make(chan askpassAnswer, 1)

	b.mu.Lock()
	b.pending[id] = answers
	b.mu.Unlock()

	defer func() {
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
	}()

	b.notifier.Emit(EventAskpass, AskpassRequest{ID: id, Prompt: req.Prompt, Secret: req.Secret})

	select {
	case a := <-answers:
		return a.answer, a.ok
	case <-ctx.Done():
		return "", false
	}
}

func (b *AskpassBroker) answer(id, answer string, ok bool) error {
	b.mu.Lock()
	answers, found := b.pending[id]
	b.mu.Unlock()

	if !found {
		return invalidArgument("no open question with this id")
	}

	// De buffer van 1 voorkomt dat dit blokkeert; een tweede antwoord op dezelfde vraag valt weg.
	select {
	case answers <- askpassAnswer{answer: answer, ok: ok}:
	default:
	}

	return nil
}

// AskpassService is de kant van de broker die de frontend mag aanroepen.
type AskpassService struct {
	broker *AskpassBroker
}

// NewAskpassService maakt een AskpassService.
func NewAskpassService(broker *AskpassBroker) *AskpassService {
	return &AskpassService{broker: broker}
}

// Answer beantwoordt vraag id; ok onwaar betekent dat de gebruiker annuleerde.
func (s *AskpassService) Answer(id, answer string, ok bool) error {
	return s.broker.answer(id, answer, ok)
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}
