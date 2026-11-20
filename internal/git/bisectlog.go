package git

import (
	"context"
	"os"
	"path/filepath"
)

// bisectLogFile is waar de app in de git-map het logboek van de laatste bisect bewaart.
const bisectLogFile = "git-client-mx-bisect.log"

// BisectLog geeft het logboek van de lopende bisect (`git bisect log`): de commando's waarmee hij
// opnieuw te spelen is.
func (r *Runner) BisectLog(ctx context.Context, root string) (string, error) {
	out, err := r.Read(ctx, root, "bisect", "log")
	if err != nil {
		return "", err
	}

	return string(out), nil
}

// SaveBisectLog bewaart het logboek van de lopende bisect in de git-map van root, voor een
// volgende BisectReplay. Een eerder bewaard logboek wordt overschreven.
func (r *Runner) SaveBisectLog(ctx context.Context, root string) error {
	gitDir, _, err := r.GitDirs(ctx, root)
	if err != nil {
		return err
	}
	log, err := r.BisectLog(ctx, root)
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(gitDir, bisectLogFile), []byte(log), 0o600)
}

// SavedBisectLog geeft het bewaarde logboek van de laatste gestopte bisect; ok is onwaar als er
// geen is.
func (r *Runner) SavedBisectLog(ctx context.Context, root string) (log string, ok bool) {
	gitDir, _, err := r.GitDirs(ctx, root)
	if err != nil {
		return "", false
	}
	data, err := os.ReadFile(filepath.Join(gitDir, bisectLogFile))
	if err != nil || len(data) == 0 {
		return "", false
	}

	return string(data), true
}

// BisectReplay speelt het bewaarde logboek opnieuw af (`git bisect replay`): dezelfde start en
// dezelfde oordelen, waarna git de commit klaarzet die nog getest moet worden. Het bestand is het
// eigen bewaarde logboek in de git-map, nooit een pad van de aanroeper.
func (r *Runner) BisectReplay(ctx context.Context, root string) error {
	gitDir, _, err := r.GitDirs(ctx, root)
	if err != nil {
		return err
	}
	file := filepath.Join(gitDir, bisectLogFile)
	if _, err := os.Stat(file); err != nil {
		return err
	}

	_, err = r.Run(ctx, root, "bisect", "replay", file)

	return err
}
