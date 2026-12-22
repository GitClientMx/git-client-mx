package toolchain

import "encoding/json"

// BuildCommand is het commando dat controleert of het project in dir bouwt, zonder de tests te draaien; leeg als er niets te
// herkennen valt. Eén ecosysteem telt, in deze volgorde: dat van een backend wint van een package.json ernaast, want de basis
// van de repository is wat de controle bouwt. PHP en Python hebben geen bouwstap.
func BuildCommand(dir string, windows bool) string {
	files := Dir(dir)
	projects := map[Ecosystem]Project{}
	for _, project := range DetectFiles(files, windows) {
		projects[project.Ecosystem] = project
	}

	for _, ecosystem := range []Ecosystem{Go, Rust, DotNet, Maven, Gradle, Node} {
		project, ok := projects[ecosystem]
		if !ok {
			continue
		}
		switch ecosystem {
		case Go:
			return "go build ./..."
		case Rust:
			return "cargo check"
		case DotNet:
			// Zonder testcommando staan er meer solutions of projecten in de map, en dan weigert dotnet build ook.
			if project.Test == "" {
				return ""
			}

			return "dotnet build"
		case Maven:
			return wrapper(files.Names, windows, "mvnw", "mvn") + " compile"
		case Gradle:
			// assemble bestaat in elk soort project, ook in Android; het bouwt en draait geen tests.
			return wrapper(files.Names, windows, "gradlew", "gradle") + " assemble"
		case Node:
			return nodeBuild(files)
		}
	}

	return ""
}

// nodeBuild is het build-script van package.json, anders het typecheck-script.
func nodeBuild(files Files) string {
	var manifest struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(files.Read("package.json"), &manifest) != nil {
		return ""
	}
	for _, script := range []string{"build", "typecheck", "type-check", "tsc"} {
		if _, ok := manifest.Scripts[script]; ok {
			return "npm run " + script
		}
	}

	return ""
}
