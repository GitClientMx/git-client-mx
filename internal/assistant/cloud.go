package assistant

import (
	"context"
	"errors"
	"slices"
	"strings"

	"git-client-mx/internal/llm"
	"git-client-mx/internal/services"
)

// Aanbieders in de cloud naast Claude: Mistral, Gemini en OpenAI, voor wie geen Claude heeft. Ze spreken het
// OpenAI-formaat (llm.KindOpenAI) op een vast adres. Elke aanbieder heeft een eigen sleutel in de kluis en een eigen model;
// de modellen komen van de aanbieder zelf (llm.ListModels), zodat de lijst niet veroudert. Een fout valt nooit terug op
// Claude of een andere aanbieder: dat zou de code ergens heen sturen waar de gebruiker niet voor koos.

// De aanbieders in de cloud.
const (
	ProviderMistral = "mistral"
	ProviderGemini  = "gemini"
	ProviderOpenAI  = "openai"
)

// Cloud is een aanbieder in de cloud.
type Cloud struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Host is waar de tekst heen gaat.
	Host string `json:"host"`
	// KeyURL is de pagina waar de gebruiker een sleutel maakt.
	KeyURL string `json:"keyUrl"`
	// base is het adres waar /chat/completions en /models aan hangen.
	base string
}

// Clouds zijn de aanbieders in de cloud, in de volgorde van Instellingen.
var Clouds = []Cloud{
	{ID: ProviderMistral, Name: "Mistral", Host: "api.mistral.ai", KeyURL: "https://console.mistral.ai/api-keys", base: "https://api.mistral.ai/v1"},
	{ID: ProviderGemini, Name: "Google Gemini", Host: "generativelanguage.googleapis.com", KeyURL: "https://aistudio.google.com/apikey",
		base: "https://generativelanguage.googleapis.com/v1beta/openai"},
	{ID: ProviderOpenAI, Name: "OpenAI", Host: "api.openai.com", KeyURL: "https://platform.openai.com/api-keys", base: "https://api.openai.com/v1"},
}

// CloudStatus is wat Instellingen van een aanbieder in de cloud weet; nooit de sleutel.
type CloudStatus struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Host   string `json:"host"`
	KeyURL string `json:"keyUrl"`
	HasKey bool   `json:"hasKey"`
	// Model is het gekozen model, of leeg.
	Model string `json:"model"`
}

// CloudBilling is de soort in het Detail van CodeCloudProblem als de aanbieder weigert omdat het account geen abonnement of
// budget voor de API heeft (HTTP 402).
const CloudBilling = "billing"

// CloudKey is de soort als de aanbieder de sleutel weigert (HTTP 401 of 403) midden in een gesprek.
const CloudKey = "key"

// CloudError is een fout van een aanbieder in de cloud. Status is de HTTP-status, als die er was.
type CloudError struct {
	Provider string
	Kind     string
	Detail   string
	Status   int
}

func (e CloudError) Error() string {
	return e.Provider + ": " + e.Kind + ": " + e.Detail
}

// cloudOf geeft de aanbieder met id.
func cloudOf(id string) (Cloud, bool) {
	index := slices.IndexFunc(Clouds, func(cloud Cloud) bool { return cloud.ID == id })
	if index < 0 {
		return Cloud{}, false
	}

	return Clouds[index], true
}

// knownProvider zegt of id iemand is die een kleine functie kan doen.
func knownProvider(id string) bool {
	_, cloud := cloudOf(id)

	return id == ProviderClaude || id == ProviderLocal || cloud
}

// cloudKeyName is de naam in de kluis van de sleutel van een aanbieder.
func cloudKeyName(id string) string {
	return "cloud:" + id
}

// cloudKey is de bewaarde sleutel van een aanbieder, of leeg.
func (s *Service) cloudKey(id string) string {
	if s.vault == nil {
		return ""
	}

	return s.vault.Get(cloudKeyName(id))
}

// cloudBase is het adres van een aanbieder; een test zet er een eigen adres voor in de plaats.
func (s *Service) cloudBase(cloud Cloud) string {
	if base, ok := s.options.CloudBases[cloud.ID]; ok {
		return base
	}

	return cloud.base
}

// describeClouds is wat Instellingen van de aanbieders in de cloud weet.
func (s *Service) describeClouds(models map[string]string) []CloudStatus {
	statuses := make([]CloudStatus, 0, len(Clouds))
	for _, cloud := range Clouds {
		statuses = append(statuses, CloudStatus{
			ID: cloud.ID, Name: cloud.Name, Host: cloud.Host, KeyURL: cloud.KeyURL,
			HasKey: s.cloudKey(cloud.ID) != "", Model: models[cloud.ID],
		})
	}

	return statuses
}

// cloudTarget is het doel voor een kleine functie bij aanbieder id: met sleutel en model, anders CodeCloudSetup.
func (s *Service) cloudTarget(id string) (LocalTarget, error) {
	cloud, err := requireCloud(id)
	if err != nil {
		return LocalTarget{}, err
	}

	key := s.cloudKey(id)
	if key == "" {
		return LocalTarget{}, &services.Error{Code: CodeCloudSetup, Detail: cloud.Name + ": no key"}
	}

	var model string
	for _, status := range s.smallThings().Clouds {
		if status.ID == id {
			model = status.Model
		}
	}
	if model == "" {
		return LocalTarget{}, &services.Error{Code: CodeCloudSetup, Detail: cloud.Name + ": no model"}
	}

	return LocalTarget{Endpoint: s.cloudBase(cloud), Model: model, Key: key, Provider: id, Timeout: s.options.LocalTimeout}, nil
}

// requireCloud geeft de aanbieder met id, of een fout voor de frontend.
func requireCloud(id string) (Cloud, error) {
	cloud, ok := cloudOf(id)
	if !ok {
		return Cloud{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "unknown provider: " + id}
	}

	return cloud, nil
}

// cloudFailure vertaalt een fout van de aanbieder naar die van de service. Een geweigerde sleutel is CodeKeyRejected.
// cloudDetail is de tekst van een fout van een aanbieder in de cloud: "naam: soort: melding", met de soort billing bij 402
// en key bij 401 of 403, zodat de frontend zegt wat er moet gebeuren.
func cloudDetail(failure CloudError) string {
	name := failure.Provider
	if cloud, ok := cloudOf(failure.Provider); ok {
		name = cloud.Name
	}

	kind := failure.Kind
	switch failure.Status {
	case 401, 403:
		kind = CloudKey
	case 402:
		kind = CloudBilling
	}

	return name + ": " + kind + ": " + failure.Detail
}

func cloudFailure(cloud Cloud, err error) error {
	if errors.Is(err, context.Canceled) {
		return &services.Error{Code: services.CodeCancelled}
	}

	if endpoint, ok := errors.AsType[llm.EndpointError](err); ok {
		switch endpoint.Status {
		case 401, 403:
			return &services.Error{Code: CodeKeyRejected, Detail: cloud.Name + ": " + endpoint.Detail}
		case 402:
			// De sleutel is goed, maar het account heeft geen abonnement of budget voor de API: modellen opvragen mag dan wel.
			return &services.Error{Code: CodeCloudProblem, Detail: cloud.Name + ": " + CloudBilling + ": " + endpoint.Detail}
		}

		return &services.Error{Code: CodeCloudProblem, Detail: cloud.Name + ": " + endpoint.Kind + ": " + endpoint.Detail}
	}

	return &services.Error{Code: CodeCloudProblem, Detail: cloud.Name + ": " + err.Error()}
}

// SaveCloudKey controleert de sleutel van een aanbieder in de cloud bij die aanbieder (de modellen opvragen kost niets) en
// bewaart hem versleuteld in assistant-secrets.dat, nooit in settings.json. Leeg haalt de sleutel weg.
func (s *Service) SaveCloudKey(ctx context.Context, provider, key string) (Status, error) {
	cloud, err := requireCloud(provider)
	if err != nil {
		return Status{}, err
	}

	key = strings.TrimSpace(key)
	if strings.ContainsAny(key, "\r\n\x00 ") {
		return Status{}, &services.Error{Code: CodeKeyShape}
	}

	if key != "" {
		if _, err := llm.ListModels(ctx, llm.Config{BaseURL: s.cloudBase(cloud), Key: key, Timeout: s.options.LocalTimeout}); err != nil {
			return Status{}, cloudFailure(cloud, err)
		}
	}

	if err := s.vault.Set(cloudKeyName(provider), key); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.Status(ctx), nil
}

// CloudModels zijn de chatmodellen van een aanbieder in de cloud, zoals die ze nu aanbiedt. Er moet een sleutel zijn.
func (s *Service) CloudModels(ctx context.Context, provider string) ([]string, error) {
	cloud, err := requireCloud(provider)
	if err != nil {
		return nil, err
	}

	key := s.cloudKey(provider)
	if key == "" {
		return nil, &services.Error{Code: CodeCloudSetup, Detail: cloud.Name + ": no key"}
	}

	models, err := llm.ListModels(ctx, llm.Config{BaseURL: s.cloudBase(cloud), Key: key, Timeout: s.options.LocalTimeout})
	if err != nil {
		return nil, cloudFailure(cloud, err)
	}

	return models, nil
}

// SaveCloudModel bewaart het model van een aanbieder in de cloud; leeg haalt de keuze weg.
func (s *Service) SaveCloudModel(ctx context.Context, provider, model string) (Status, error) {
	if _, err := requireCloud(provider); err != nil {
		return Status{}, err
	}

	model = strings.TrimSpace(model)
	if strings.ContainsAny(model, "\r\n\x00") || len(model) > 200 {
		return Status{}, &services.Error{Code: services.CodeInvalidArgument, Detail: "not a model name"}
	}

	if err := s.options.Settings.SetCloudModel(provider, model); err != nil {
		return Status{}, &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}

	return s.Status(ctx), nil
}
