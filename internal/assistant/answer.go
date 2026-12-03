package assistant

import (
	"encoding/json"
	"errors"
	"strings"
)

// errNoJSON is een antwoord zonder JSON-object erin.
var errNoJSON = errors.New("the answer holds no JSON object")

// decodeAnswer leest het eerste JSON-object uit een antwoord van het model in into. Wat ervoor staat (een codeblok of
// een inleidende zin) en wat erna komt (een opmerking, nog een accolade) telt niet: de prompts vragen alleen JSON, maar
// een model houdt zich daar niet altijd aan.
func decodeAnswer(text string, into any) error {
	start := strings.IndexByte(text, '{')
	if start < 0 {
		return errNoJSON
	}

	return json.NewDecoder(strings.NewReader(text[start:])).Decode(into)
}
