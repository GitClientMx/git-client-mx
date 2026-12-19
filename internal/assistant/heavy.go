package assistant

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/llm"
	"git-client-mx/internal/services"
)

// Het zware werk (het gesprek, review, conflicten, de geschiedenis, regels, verhaal, tour, …) gaat naar Claude, of naar één
// aanbieder in de cloud die de gebruiker daarvoor koos, met een eigen model: zwaar werk vraagt meestal een groter model dan
// een commitbericht. Een Prompt krijgt zijn route mee (Prompt.cloud) als de service hem bouwt; Complete volgt die route.
// Zo toont de preview de echte bestemming, en gaat er nooit iets naar Claude als de gebruiker een ander koos.

// heavyTimeout: een groot model doet over een review of een conflict langer dan over een commitbericht.
const heavyTimeout = 10 * time.Minute

// Heavy is wie het zware werk doet, voor Instellingen.
type Heavy struct {
	// Provider is "claude" of een aanbieder in de cloud (zie Clouds).
	Provider string `json:"provider"`
	// Model is het model bij een aanbieder in de cloud; bij Claude staat het model in Status.Model.
	Model string `json:"model"`
}

// heavy leest de keuze voor het zware werk; zonder (geldige) keuze is het Claude.
func (s *Service) heavy() Heavy {
	if s.options.Settings == nil {
		return Heavy{Provider: ProviderClaude}
	}

	prefs, err := s.options.Settings.Assistant()
	if _, cloud := cloudOf(prefs.HeavyProvider); err != nil || !cloud {
		return Heavy{Provider: ProviderClaude}
	}

	return Heavy{Provider: prefs.HeavyProvider, Model: prefs.HeavyModel}
}

// heavyRoute is de aanbieder in de cloud voor het zware werk, met sleutel en model; aimed is false bij Claude. Ontbreekt de
// sleutel of het model, dan CodeCloudSetup: er gaat dan niets uit, ook niet naar Claude.
func (s *Service) heavyRoute() (target LocalTarget, aimed bool, err error) {
	heavy := s.heavy()
	if heavy.Provider == ProviderClaude {
		return LocalTarget{}, false, nil
	}

	cloud, err := requireCloud(heavy.Provider)
	if err != nil {
		return LocalTarget{}, false, err
	}

	key := s.cloudKey(heavy.Provider)
	if key == "" {
		return LocalTarget{}, false, &services.Error{Code: CodeCloudSetup, Detail: cloud.Name + ": no key"}
	}
	if heavy.Model == "" {
		return LocalTarget{}, false, &services.Error{Code: CodeCloudSetup, Detail: cloud.Name + ": no model"}
	}

	timeout := s.options.LocalTimeout
	if timeout <= 0 {
		timeout = heavyTimeout
	}

	return LocalTarget{Endpoint: s.cloudBase(cloud), Model: heavy.Model, Key: key, Provider: heavy.Provider, Timeout: timeout}, true, nil
}

// heavyKey is de sleutel van Claude als Claude het zware werk doet. Doet een aanbieder in de cloud het, dan is de sleutel
// leeg en is alleen nodig dat die aanbieder een sleutel en een model heeft.
func (s *Service) heavyKey() (string, error) {
	_, aimed, err := s.heavyRoute()
	if err != nil {
		return "", err
	}
	if aimed {
		return "", nil
	}

	return s.requireKey()
}

// aimHeavy richt een Prompt van het zware werk op wie het doet: bij een aanbieder in de cloud krijgt hij die als route,
// met het model en de bestemming die de preview toont. Bij Claude blijft hij zoals hij is.
func (s *Service) aimHeavy(prompt Prompt) (Prompt, error) {
	target, aimed, err := s.heavyRoute()
	if err != nil || !aimed {
		return prompt, err
	}

	prompt.Provider, prompt.Model = target.label(), target.Model
	prompt.Destination, prompt.Remote = target.Host(), false
	prompt.cloud = &target

	return prompt, nil
}

// SaveHeavy bewaart wie het zware werk doet: "claude", of een aanbieder in de cloud met een model. Of die aanbieder al een
// sleutel heeft, controleert de aanroep zelf (CodeCloudSetup); hier gaat het om de keuze.
func (s *Service) SaveHeavy(ctx context.Context, provider, model string) (Status, error) {
	model = strings.TrimSpace(model)

	switch {
	case provider == ProviderClaude || provider == "":
		provider, model = "", ""
	case !knownProvider(provider) || provider == ProviderLocal:
		return Status{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "unknown provider: " + provider}
	case model == "" || strings.ContainsAny(model, "\r\n\x00") || len(model) > 200:
		return Status{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "not a model name"}
	}

	if err := s.options.Settings.SetHeavy(provider, model); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.Status(ctx), nil
}

// Route is waar een lus met tools (het gesprek, een vraag aan de geschiedenis) heen stuurt: de adapter, het model, en wat
// de preview als bestemming toont.
type Route struct {
	Provider llm.Provider
	Model    string
	// Label is "claude" of het id van de aanbieder in de cloud (Prompt.Provider, het commandolog).
	Label string
	// Destination is de host in de preview.
	Destination string
}

// claudeRoute stuurt naar Claude met de sleutel van Claude.
func claudeRoute(key, model string, extra []option.RequestOption) (Route, error) {
	provider, err := llm.New(llm.KindAnthropic, llm.Config{Key: key, Anthropic: extra})
	if err != nil {
		return Route{}, err
	}

	return Route{Provider: provider, Model: ModelOr(model), Label: ProviderClaude, Destination: "api.anthropic.com"}, nil
}

// cloudRoute stuurt naar een aanbieder in de cloud, met diens sleutel; de sleutel van Claude komt er niet bij.
func cloudRoute(target LocalTarget) (Route, error) {
	provider, err := llm.New(llm.KindOpenAI, llm.Config{Key: target.Key, BaseURL: target.Endpoint, Timeout: target.Timeout})
	if err != nil {
		return Route{}, err
	}

	return Route{Provider: cloudProvider{Provider: provider, id: target.Provider}, Model: target.Model, Label: target.label(), Destination: target.Host()}, nil
}

// fit haalt uit een aanvraag wat de aanbieder niet kent: een cache-markering, een fallback-model, denken en effort. Een
// OpenAI-model zonder redeneren weigert bijvoorbeeld de hele aanvraag als reasoning_effort meegaat.
func (r Route) fit(request llm.Request) llm.Request {
	capabilities := r.Provider.Capabilities()
	if !capabilities.Cache {
		request.Cache = false
	}
	if !capabilities.Fallback {
		request.Fallback = false
	}
	if !capabilities.Thinking {
		request.Thinking, request.Effort = llm.ThinkingOff, ""
	}

	return request
}

// cloudProvider maakt van een fout van het eindpunt een CloudError met het id van de aanbieder, zodat classify en aiError
// de naam en de soort (zoals billing bij 402) kunnen tonen.
type cloudProvider struct {
	llm.Provider
	id string
}

func (p cloudProvider) Send(ctx context.Context, request llm.Request, handler llm.Handler) (llm.Response, error) {
	response, err := p.Provider.Send(ctx, request, handler)
	if endpoint, ok := errors.AsType[llm.EndpointError](err); ok {
		return response, CloudError{Provider: p.id, Kind: endpoint.Kind, Detail: endpoint.Detail, Status: endpoint.Status}
	}

	return response, err
}

// isCloudError zegt of err van een aanbieder in de cloud komt.
func isCloudError(err error) bool {
	_, ok := errors.AsType[CloudError](err)

	return ok
}

// heavyLoop is de Route voor een lus met tools van het zware werk: de aanbieder in de cloud als de gebruiker die koos,
// anders Claude met de sleutel van Claude (CodeNoKey zonder).
func (s *Service) heavyLoop() (Route, error) {
	target, aimed, err := s.heavyRoute()
	if err != nil {
		return Route{}, err
	}
	if aimed {
		return cloudRoute(target)
	}

	key, err := s.requireKey()
	if err != nil {
		return Route{}, err
	}

	return claudeRoute(key, s.currentModel(), s.options.Client)
}
