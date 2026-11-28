package mcp

import "fmt"

// Bladeren door een lange lijst: `offset` in de vraag, `nextOffset` in het antwoord zolang er meer is. Dezelfde vorm als get_log, en zonder
// toestand: er is geen cursor die kan verlopen, en elke vraag staat op zichzelf.
//
// Besluiten:
//   - Geen `cursor` zoals bij de lijsten van het protocol zelf (tools/list, prompts/list, resources/list). Die lijsten zijn klein en vast,
//     en een client die nextCursor negeert zou er tools door missen; een tool die zijn eigen lijst afkapt, heeft aan een offset genoeg.
//   - Lijsten die de tool zelf in het geheugen heeft (get_log, de snapshots, de tags, de reflog, de gezondheidslijst, de treffers van
//     search_files) bladeren met window. list_issues en list_pull_requests komen van de forge: daar vraagt de forge-laag pagina's tot er genoeg
//     zijn (zie forge.pagedList), en een offset telt de items zoals de forge ze geeft, vóór de filters assignee, author, reviewer en base. Ze
//     reiken maar tot services.MaxOpenOffset: dieper bladeren kost de forge meer verzoeken.

// maxOffset is hoe ver een offset mag wijzen; alle lijsten hier zijn korter, en een absurde waarde is een fout van het model.
const maxOffset = 100000

// offsetProperty is het schema van het argument offset voor een lijst van what.
func offsetProperty(what string) map[string]any {
	return offsetUpTo(what, maxOffset)
}

// offsetUpTo is offsetProperty voor een lijst die minder ver reikt.
func offsetUpTo(what string, most int) map[string]any {
	return map[string]any{
		"type": "integer", "minimum": 0, "maximum": most,
		"description": fmt.Sprintf("Skip this many %s first: pass nextOffset from the previous answer to get the next page", what),
	}
}

// checkOffset weigert een offset die niet kan.
func checkOffset(offset int) error {
	return checkOffsetUpTo(offset, maxOffset)
}

// checkOffsetUpTo weigert een offset boven most.
func checkOffsetUpTo(offset, most int) error {
	if offset < 0 || offset > most {
		return toolError(fmt.Sprintf("offset must be between 0 and %d.", most))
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
