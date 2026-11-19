// Command release-notes schrijft de release-notes van een tag naar stdout: wat er veranderd is sinds de
// vorige tag. De release-workflow (.forgejo/workflows/release.yml) roept het aan; zie
// internal/releasenotes voor wat er in komt.
//
//	go run ./cmd/release-notes -ref v0.11.0 -previous v0.10.0 > notes.md
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"git-client-mx/internal/git"
	"git-client-mx/internal/releasenotes"
)

func main() {
	os.Exit(run())
}

func run() int {
	ref := flag.String("ref", "", "de tag (of branch) waar de notes bij horen")
	previous := flag.String("previous", "", "de vorige tag; leeg bij de eerste release")
	dir := flag.String("dir", ".", "de repository")
	flag.Parse()

	if *ref == "" {
		fmt.Fprintln(os.Stderr, "release-notes: -ref is verplicht")

		return 2
	}

	notes, err := releasenotes.Build(context.Background(), git.NewRunner(), *dir, *previous, *ref)
	if err != nil {
		fmt.Fprintln(os.Stderr, "release-notes:", err)

		return 1
	}

	fmt.Print(notes)

	return 0
}
