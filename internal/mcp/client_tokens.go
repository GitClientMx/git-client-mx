package mcp

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Een eigen token per client die de gebruiker vertrouwt (ApprovalTrust). Trust laat de eigen toestemmingsvraag van de client genoeg zijn;
// dat mag alleen gelden voor die client, niet voor elk lokaal proces met het gedeelde token dat zich net zo noemt (clientInfo.name kiest de
// client zelf).
//
// Besluiten:
//   - Het gedeelde token blijft voor elke client werken; met het gedeelde token geldt trust alleen niet: de app vraagt het dan zelf.
//   - Kiest de gebruiker trust, dan maakt de app een token voor die naam; kiest hij iets anders, dan verdwijnt het. De gebruiker geeft het
//     de client met Configuratie kopiëren bij die client (EndpointService.CopyConfig).
//   - Een verzoek met een eigen token is van die client: trust geldt alleen als de naam die de client opgeeft dezelfde is (Endpoint.Confirm).
//   - Token vernieuwen vernieuwt ook de eigen tokens: het is de knop voor "iemand heeft het token gezien".
//   - De tokens staan in dezelfde kluis als het gedeelde token, als clientTokenPrefix plus de naam. Met een vast gedeeld token
//     (Options.Token: de servermodus en tests) staan ze alleen in het geheugen, zoals dat token zelf nergens bewaard wordt.

// clientTokenPrefix gaat voor de naam van een client in mcp-secrets.dat.
const clientTokenPrefix = "client:"

// tokenStore bewaart de eigen tokens: *settings.Vault, of memoryTokens.
type tokenStore interface {
	Get(name string) string
	Set(name, value string) error
	Names() []string
}

// memoryTokens is een tokenStore in het geheugen, voor een endpoint met een vast token.
type memoryTokens struct {
	mu     sync.Mutex
	values map[string]string
}

func (m *memoryTokens) Get(name string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.values[name]
}

func (m *memoryTokens) Set(name, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if value == "" {
		delete(m.values, name)
	} else {
		m.values[name] = value
	}

	return nil
}

func (m *memoryTokens) Names() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Sorted(maps.Keys(m.values))
}

type holderKey struct{}

// withHolder geeft ctx met de client wiens eigen token het verzoek droeg (Incoming.Holder); leeg is het gedeelde token.
func withHolder(ctx context.Context, holder string) context.Context {
	return context.WithValue(ctx, holderKey{}, holder)
}

// holderOf is de client wiens eigen token het verzoek droeg, of leeg.
func holderOf(ctx context.Context) string {
	holder, _ := ctx.Value(holderKey{}).(string)

	return holder
}

// clientTokens zijn de eigen tokens van clients, op naam (Server.clientTokens). Een token met een andere vorm dan NewToken telt niet.
func (e *Endpoint) clientTokens() map[string]string {
	tokens := map[string]string{}
	for _, name := range e.tokens.Names() {
		client, ok := strings.CutPrefix(name, clientTokenPrefix)
		if !ok || client == "" {
			continue
		}
		if token := e.tokens.Get(name); ValidToken(token) {
			tokens[client] = token
		}
	}

	return tokens
}

// clientToken is het eigen token van client, of leeg.
func (e *Endpoint) clientToken(client string) string {
	if token := e.tokens.Get(clientTokenPrefix + client); ValidToken(token) {
		return token
	}

	return ""
}

// ensureClientToken maakt een eigen token voor client als die er nog geen heeft.
func (e *Endpoint) ensureClientToken(client string) error {
	if e.clientToken(client) != "" {
		return nil
	}

	return e.tokens.Set(clientTokenPrefix+client, NewToken())
}

// dropClientToken haalt het eigen token van client weg; een verzoek of stroom met dat token werkt meteen niet meer.
func (e *Endpoint) dropClientToken(client string) error {
	if e.tokens.Get(clientTokenPrefix+client) == "" {
		return nil
	}

	return e.tokens.Set(clientTokenPrefix+client, "")
}

// renewClientTokens geeft elke client met een eigen token een nieuw.
func (e *Endpoint) renewClientTokens() error {
	for client := range e.clientTokens() {
		if err := e.tokens.Set(clientTokenPrefix+client, NewToken()); err != nil {
			return err
		}
	}

	return nil
}
