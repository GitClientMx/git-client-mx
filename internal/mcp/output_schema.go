package mcp

import (
	"encoding"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Een outputSchema voor tools die een object teruggeven, naast de tekst: `structuredContent` is dezelfde JSON als object, en het schema zegt
// welke vorm hij heeft. Een client die het schema volgt, hoeft de tekst niet te raden.
//
// Besluiten:
//   - Het schema komt uit het Go-type van het antwoord (`tool.output`), niet uit een tekst die iemand bijhoudt: het kan dus niet uit de pas
//     lopen met de code, en een test controleert dat echte antwoorden eraan voldoen.
//   - Alleen tools die een object teruggeven. `structuredContent` is volgens het protocol een object; een tool die een lijst of tekst geeft
//     (list_stashes, list_remotes, get_diff) krijgt er geen, want de tekst veranderen zou breken wat clients nu al lezen.
//   - Een lijst, map of verwijzing mag `null` zijn. Dat is eerlijker dan beloven dat het nooit gebeurt: een client die het schema
//     afdwingt, wijst anders een heel antwoord af om één lege lijst.
//   - Een veld is verplicht, tenzij het `omitempty` of `omitzero` heeft.

var (
	timeType          = reflect.TypeFor[time.Time]()
	rawMessageType    = reflect.TypeFor[json.RawMessage]()
	marshalerType     = reflect.TypeFor[json.Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
)

// outputSchemaOf is het JSON-schema van de waarde die een tool teruggeeft, gegeven een voorbeeld van dat type (de nulwaarde volstaat). Nil als
// het geen struct is: alleen een object kan structuredContent zijn.
func outputSchemaOf(example any) map[string]any {
	if example == nil {
		return nil
	}

	kind := reflect.TypeOf(example)
	for kind.Kind() == reflect.Pointer {
		kind = kind.Elem()
	}
	if kind.Kind() != reflect.Struct {
		return nil
	}

	return typeSchema(kind, map[reflect.Type]bool{})
}

// anything is een schema dat alles toelaat.
func anything() map[string]any { return map[string]any{} }

func typeSchema(kind reflect.Type, visiting map[reflect.Type]bool) map[string]any {
	switch {
	case kind == timeType:
		return map[string]any{"type": "string", "format": "date-time"}
	case kind == rawMessageType || kind.Kind() == reflect.Interface:
		return anything()
	case kind.Kind() == reflect.Pointer:
		return map[string]any{"anyOf": []any{typeSchema(kind.Elem(), visiting), map[string]any{"type": "null"}}}
	case implements(kind, marshalerType):
		// Het type bepaalt zelf hoe hij eruitziet; wat het wordt, valt hier niet te zeggen.
		return anything()
	case implements(kind, textMarshalerType):
		return map[string]any{"type": "string"}
	}

	switch kind.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return map[string]any{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Slice:
		if kind.Elem().Kind() == reflect.Uint8 {
			return map[string]any{"type": []any{"string", "null"}}
		}

		return map[string]any{"type": []any{"array", "null"}, "items": typeSchema(kind.Elem(), visiting)}
	case reflect.Array:
		return map[string]any{"type": "array", "items": typeSchema(kind.Elem(), visiting)}
	case reflect.Map:
		return map[string]any{"type": []any{"object", "null"}, "additionalProperties": typeSchema(kind.Elem(), visiting)}
	case reflect.Struct:
		return structSchema(kind, visiting)
	default:
		return anything()
	}
}

// implements zegt of het type, of een verwijzing ernaar, de interface heeft: encoding/json roept ook de methoden op een verwijzing aan.
func implements(kind, iface reflect.Type) bool {
	return kind.Implements(iface) || reflect.PointerTo(kind).Implements(iface)
}

func structSchema(kind reflect.Type, visiting map[reflect.Type]bool) map[string]any {
	// Een type dat naar zichzelf verwijst, wordt bij de tweede keer "alles": het schema is geen boom van onbepaalde diepte.
	if visiting[kind] {
		return anything()
	}
	visiting[kind] = true
	defer delete(visiting, kind)

	properties := map[string]any{}
	var required []string
	addFields(kind, true, 0, properties, &required, map[string]int{}, visiting)

	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

// addFields zet de velden van een struct in properties, zoals encoding/json ze ziet: de naam uit de tag, zonder `-`, en de velden van een
// ingebed type als die van de struct zelf. always is onwaar binnen een ingebedde verwijzing, die nil kan zijn: daar is niets verplicht.
// Heten twee velden hetzelfde, dan wint het veld op de laagste diepte (het eigen veld boven dat van een ingebed type), zoals bij encoding/json,
// en komt de naam hooguit één keer in required: een lijst met dubbele namen is geen geldig schema.
func addFields(
	kind reflect.Type, always bool, depth int, properties map[string]any, required *[]string, depths map[string]int, visiting map[reflect.Type]bool,
) {
	for i := range kind.NumField() {
		field := kind.Field(i)

		// Precies `json:"-"` slaat het veld over; `json:"-,"` is een veld met de naam "-".
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")

		if field.Anonymous && name == "" {
			embedded, pointer := field.Type, false
			if embedded.Kind() == reflect.Pointer {
				embedded, pointer = embedded.Elem(), true
			}
			if embedded.Kind() == reflect.Struct {
				addFields(embedded, always && !pointer, depth+1, properties, required, depths, visiting)

				continue
			}
		}
		if !field.IsExported() {
			continue
		}

		if name == "" {
			name = field.Name
		}
		if shallower, taken := depths[name]; taken && shallower < depth {
			continue
		}
		depths[name] = depth
		*required = slices.DeleteFunc(*required, func(other string) bool { return other == name })
		properties[name] = typeSchema(field.Type, visiting)

		optional := false
		for _, option := range strings.Split(options, ",") {
			optional = optional || option == "omitempty" || option == "omitzero"
		}
		if always && !optional {
			*required = append(*required, name)
		}
	}
}
