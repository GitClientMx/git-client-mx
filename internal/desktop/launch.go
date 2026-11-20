package desktop

import (
	"os"
	"path/filepath"
	"strings"
)

// RepositoryArgument geeft de map die de gebruiker de app als argument meegaf (`git-client-mx .` of `git-client-mx
// C:\code\app`), als absoluut pad, of "" als er geen is (roadmap 59). args is os.Args[1:]. Opties met "-" ervoor, zoals
// MinimisedFlag, tellen niet mee. Een relatief pad is relatief aan workingDir: de map waar de gebruiker in zat, ook als
// dit een tweede start is die naar de lopende app doorgegeven wordt. Het moet een bestaande map zijn; of het een
// repository is, beoordeelt de app zelf bij het openen, met een eigen melding.
//
// Dit leest alleen wat de gebruiker zelf in zijn eigen terminal typte. Een link van elders (gcmx://) is bewust niet
// hetzelfde: die kan van iemand anders komen en krijgt een eigen, voorzichtiger pad.
func RepositoryArgument(args []string, workingDir string) string {
	for _, arg := range args {
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}

		path := arg
		if !filepath.IsAbs(path) {
			if workingDir == "" {
				return ""
			}
			path = filepath.Join(workingDir, path)
		}
		path = filepath.Clean(path)

		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path
		}

		// Het eerste argument dat geen map is, wijst niets aan: een volgend argument raden is niet aan de app.
		return ""
	}

	return ""
}
