package services

import (
	"context"
	"strings"
	"time"
)

// integrityTimeout is hoe lang CheckIntegrity hoogstens duurt; fsck leest elk object.
const integrityTimeout = 10 * time.Minute

// maxIntegrityLines is hoeveel regels van git fsck in het verslag komen.
const maxIntegrityLines = 500

// IntegrityReport is de uitkomst van git fsck.
type IntegrityReport struct {
	// OK betekent dat fsck geen fouten vond; Lines kan dan nog waarschuwingen hebben.
	OK bool `json:"ok"`
	// Lines is wat git zei, regel voor regel.
	Lines []string `json:"lines"`
	// Truncated: er waren meer regels dan er in Lines staan.
	Truncated bool `json:"truncated"`
}

// CheckIntegrity controleert met git fsck of alle objecten er zijn en kloppen. Losse objecten die
// nergens aan hangen laat het verslag weg: die zijn gewoon (zie Lost & found). Verandert niets.
func (s *HealthService) CheckIntegrity(ctx context.Context, root string) (IntegrityReport, error) {
	if err := s.workspace.require(root); err != nil {
		return IntegrityReport{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, integrityTimeout)
	defer cancel()

	result, err := s.workspace.git.Exec(ctx, root, true, "fsck", "--full", "--no-dangling", "--no-progress")
	if err != nil {
		return IntegrityReport{}, toError(err)
	}

	report := IntegrityReport{OK: result.ExitCode == 0, Lines: []string{}}
	for _, line := range strings.Split(string(result.Stderr)+"\n"+string(result.Stdout), "\n") {
		if line = strings.TrimRight(line, "\r "); line != "" {
			report.Lines = append(report.Lines, line)
		}
	}
	if len(report.Lines) > maxIntegrityLines {
		report.Lines, report.Truncated = report.Lines[:maxIntegrityLines], true
	}

	return report, nil
}
