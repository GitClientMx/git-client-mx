package mcp

import "fmt"

// Bladeren door een lange lijst: `offset` in de vraag, `nextOffset` in het antwoord zolang er meer is. Dezelfde vorm als get_log, en zonder
// toestand: er is geen cursor die kan verlopen, en elke vraag staat op zichzelf.
//
// Besluiten:
//   - Geen `cursor` zoals bij de lijsten van het protocol zelf (tools/list, prompts/list, resources/list). Die lijsten zijn klein en vast,
//     en een client die nextCursor negeert zou er tools door missen; een tool die zijn eigen lijst afkapt, heeft aan een offset genoeg.
//   - Alleen lijsten die de tool zelf in het geheugen heeft en afkapt. search_files, list_issues en list_pull_requests kappen af in de
//     service of bij de forge; daar komt bladeren met een wijziging in die laag, niet hier.

// maxOffset is hoe ver een offset mag wijzen; alle lijsten hier zijn korter, en een absurde waarde is een fout van het model.
const maxOffset = 100000

// offsetProperty is het schema van het argument offset voor een lijst van what.
func offsetProperty(what string) map[string]any {
	return map[string]any{
		"type": "integer", "minimum": 0, "maximum": maxOffset,
		"description": fmt.Sprintf("Skip this many %s first: pass nextOffset from the previous answer to get the next page", what),
	}
}

// checkOffset weigert een offset die niet kan.
func checkOffset(offset int) error {
	if offset < 0 || offset > maxOffset {
		return toolError(fmt.Sprintf("offset must be between 0 and %d.", maxOffset))
	}

	return nil
}

// window is de pagina van limit items vanaf offset, en de offset van de volgende pagina; die is 0 als er niets meer volgt. Een offset voorbij
// het einde geeft een lege pagina, geen fout: de lijst kan intussen korter geworden zijn. De pagina is nooit nil, zodat hij als [] in de JSON staat.
func window[T any](items []T, offset, limit int) (page []T, next int) {
	if offset >= len(items) {
		return []T{}, 0
	}

	end := min(offset+limit, len(items))
	if end < len(items) {
		next = end
	}

	return items[offset:end], next
}
