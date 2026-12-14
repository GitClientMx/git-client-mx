package settings

import "time"

// De herhaalset (agent-setup, stap 8 van de infographic): taken die de gebruiker als "goed afgelopen" markeerde, en de uitslagen van
// elke keer dat de app ze opnieuw door een wegwerp-agent liet doen. Alles staat lokaal, per repository, zoals de promptbibliotheek.

// GoldenTask is een afgeronde taak waarvan de gebruiker zei dat hij goed afliep. De referentie (de bestanden en de diff van wat destijds
// landde) wordt bij het markeren bevroren: de branch kan later weg zijn, en de herhaling vergelijkt altijd met hetzelfde.
type GoldenTask struct {
	ID string `json:"id"`
	// PromptID is de opdracht in de promptbibliotheek waaruit de taak komt.
	PromptID string `json:"promptId"`
	Task     string `json:"task"`
	Label    string `json:"label"`
	// Base is de commit waarop de oorspronkelijke agent begon; de herhaling begint daar ook.
	Base  string    `json:"base"`
	Added time.Time `json:"added"`
	// RefFiles en RefDiff zijn wat destijds landde, de diff ingekort en door redact.
	RefFiles []string `json:"refFiles"`
	RefDiff  string   `json:"refDiff"`
}

// GoldenCompare is het oordeel van Claude over een herhaling naast de referentie.
type GoldenCompare struct {
	// Verdict is "same", "partly" of "different".
	Verdict string `json:"verdict"`
	Note    string `json:"note"`
}

// GoldenResult is de uitslag van één taak in één run.
type GoldenResult struct {
	TaskID string `json:"taskId"`
	// Task is het begin van de opdracht, zodat de uitslag leesbaar blijft als de taak is weggehaald.
	Task string `json:"task"`
	// Verdict is "pass", "fail" of "error" (de herhaling kwam niet tot een oordeel).
	Verdict string `json:"verdict"`
	// Reasons zijn de redenen van een fail of error, in gewone woorden.
	Reasons []string `json:"reasons"`
	// Tests is "passed", "failed" of "none" (geen testcommando, of niet gedraaid).
	Tests string `json:"tests"`
	// Smells zijn de soorten smell die de wachtrij in de herhaling zou zien.
	Smells []string `json:"smells"`
	// Overlap is het deel van de bestanden van de referentie dat de herhaling ook raakte, in procenten.
	Overlap int `json:"overlap"`
	// Files zijn de bestanden die de herhaling veranderde.
	Files []string `json:"files"`
	// Compare is het oordeel van Claude; nil als Claude niet gevraagd kon worden.
	Compare *GoldenCompare `json:"compare"`
}

// GoldenRun is één keer de hele set draaien: wanneer, om welke reden, en wat eruit kwam.
type GoldenRun struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
	// Cause is waarom de gebruiker de set draaide, bijvoorbeeld "reworded the lint rule"; mag leeg zijn.
	Cause string `json:"cause"`
	// Bar is de drempel in procenten die op dat moment gold.
	Bar     int            `json:"bar"`
	Passed  int            `json:"passed"`
	Results []GoldenResult `json:"results"`
}

// GoldenTasks zijn de herhaaltaken van de repository met hoofdwerkmap repository, de oudste eerst.
func (s *Store) GoldenTasks(repository string) ([]GoldenTask, error) {
	return read(s, func(d data) []GoldenTask { return d.GoldenTasks[repositoryKey(repository)] })
}

// SetGoldenTasks bewaart de herhaaltaken van de repository; een lege lijst haalt ze weg.
func (s *Store) SetGoldenTasks(repository string, tasks []GoldenTask) error {
	return s.update(func(d *data) { setEntry(&d.GoldenTasks, repositoryKey(repository), tasks, len(tasks) == 0) })
}

// GoldenRuns zijn de uitslagen van de repository, de oudste eerst.
func (s *Store) GoldenRuns(repository string) ([]GoldenRun, error) {
	return read(s, func(d data) []GoldenRun { return d.GoldenRuns[repositoryKey(repository)] })
}

// SetGoldenRuns bewaart de uitslagen van de repository; een lege lijst haalt ze weg.
func (s *Store) SetGoldenRuns(repository string, runs []GoldenRun) error {
	return s.update(func(d *data) { setEntry(&d.GoldenRuns, repositoryKey(repository), runs, len(runs) == 0) })
}

// GoldenBar is de drempel in procenten van de repository; 0 als de gebruiker hem niet instelde (dan geldt de standaard van de aanroeper).
func (s *Store) GoldenBar(repository string) (int, error) {
	return read(s, func(d data) int { return d.GoldenBars[repositoryKey(repository)] })
}

// SetGoldenBar bewaart de drempel van de repository; 0 haalt hem weg.
func (s *Store) SetGoldenBar(repository string, bar int) error {
	return s.update(func(d *data) { setEntry(&d.GoldenBars, repositoryKey(repository), bar, bar == 0) })
}
