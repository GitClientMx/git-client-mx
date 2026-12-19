package assistant

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"git-client-mx/internal/services"
)

// De soorten van een probleem in een event `error`: de frontend maakt er tekst van.
const (
	ProblemBadKey     = "badKey"
	ProblemForbidden  = "forbidden"
	ProblemNotFound   = "notFound"
	ProblemRateLimit  = "rateLimit"
	ProblemOverloaded = "overloaded"
	ProblemOffline    = "offline"
	ProblemRefused    = "refused"
	ProblemTooLong    = "tooLong"
	ProblemRounds     = "rounds"
	ProblemAPI        = "api"
	// ProblemConfirm: de repository vraagt om bevestiging vooraf (roadmap 72) en dit gesprek kan niets vooraf tonen.
	ProblemConfirm = "confirm"
	// ProblemDeclined: de gebruiker verstuurde de preview van een ronde niet; er ging niets naar Claude.
	ProblemDeclined = "declined"
	// ProblemCloud: een aanbieder in de cloud gaf een fout; Detail is "naam: soort: melding", zoals bij CodeCloudProblem.
	ProblemCloud = "cloud"
)

// Problem is wat er misging: een soort, en de tekst van de API of de fout erbij.
type Problem struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// problemError is een fout die de lus zelf vaststelt (een weigering, een afgekapt antwoord).
type problemError struct {
	kind string
}

func (e problemError) Error() string {
	return e.kind
}

// keyPattern is de vorm van een sleutel van de Claude API; iets anders is vrijwel zeker een
// plakfout.
var keyPattern = regexp.MustCompile(`^sk-ant-[A-Za-z0-9_-]{20,}$`)

// errKeyShape: wat er geplakt is, lijkt geen sleutel.
var errKeyShape = errors.New("this does not look like a Claude API key; those start with sk-ant-")

// CleanKey haalt spaties om een geplakte sleutel weg en controleert de vorm.
func CleanKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if !keyPattern.MatchString(key) {
		return "", errKeyShape
	}

	return key, nil
}

// classify maakt van een fout een soort. Op het type van de API-fout en de statuscode, niet op
// tekst: die verandert per versie. Een fout midden in een stream heeft status 200 en alleen een type.
func classify(err error) Problem {
	var own problemError
	if errors.As(err, &own) {
		return Problem{Kind: own.kind}
	}

	if errors.Is(err, ErrDeclined) {
		return Problem{Kind: ProblemDeclined}
	}

	// Niemand om de preview aan te tonen (approve): de instelling blijft gelden.
	if serviceErr, ok := errors.AsType[*services.Error](err); ok && serviceErr.Code == CodeConfirmRequired {
		return Problem{Kind: ProblemConfirm}
	}

	if cloud, ok := errors.AsType[CloudError](err); ok {
		return Problem{Kind: ProblemCloud, Detail: cloudDetail(cloud)}
	}

	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		detail := apiMessage(apiErr)

		switch string(apiErr.Type()) {
		case "authentication_error":
			return Problem{Kind: ProblemBadKey, Detail: detail}
		case "permission_error":
			return Problem{Kind: ProblemForbidden, Detail: detail}
		case "not_found_error":
			return Problem{Kind: ProblemNotFound, Detail: detail}
		case "rate_limit_error":
			return Problem{Kind: ProblemRateLimit, Detail: detail}
		case "overloaded_error", "api_error":
			return Problem{Kind: ProblemOverloaded, Detail: detail}
		}

		switch apiErr.StatusCode {
		case 401:
			return Problem{Kind: ProblemBadKey, Detail: detail}
		case 403:
			return Problem{Kind: ProblemForbidden, Detail: detail}
		case 404:
			return Problem{Kind: ProblemNotFound, Detail: detail}
		case 429:
			return Problem{Kind: ProblemRateLimit, Detail: detail}
		case 500, 502, 503, 504, 529:
			return Problem{Kind: ProblemOverloaded, Detail: detail}
		}

		return Problem{Kind: ProblemAPI, Detail: detail}
	}

	var netErr net.Error
	var urlErr *url.Error
	if errors.As(err, &netErr) || errors.As(err, &urlErr) {
		return Problem{Kind: ProblemOffline, Detail: err.Error()}
	}

	return Problem{Kind: ProblemAPI, Detail: err.Error()}
}

// apiMessage is de tekst die de API bij een fout gaf, of de status als die ontbreekt. Zonder de url
// en de headers van het verzoek: die laat Error() van de SDK wel zien.
func apiMessage(err *anthropic.Error) string {
	var envelope struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(err.RawJSON()), &envelope) == nil && envelope.Error.Message != "" {
		return envelope.Error.Message
	}
	if err.Response != nil {
		return err.Response.Status
	}

	return string(err.Type())
}
