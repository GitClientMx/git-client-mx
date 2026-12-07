package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Een opmerking bij een gebied op een schermafbeelding (102). Het is een gesprek als dat bij een regel
// (65): zelfde lijst, zelfde Send to agent, zelfde antwoorden. De foto met het gebied omlijnd staat
// ernaast in de .git-map, zodat de agent hem kan bekijken; nooit in de repository.

// sideScreenshot is de Side van zo'n gesprek: er is geen regel.
const sideScreenshot = "screenshot"

const (
	// maxShotPixels begrenst wat er gedecodeerd wordt.
	maxShotPixels = 20_000_000
	areaBorder    = 3
)

// ShotMark is het gemarkeerde gebied in pixels van de foto. Alles nul is de hele foto.
type ShotMark struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// AddScreenshot bewaart een gesprek over mark op een schermafbeelding van de route page, bij de branch
// van de worktree op path. side is "before" of "after", picture de foto als data-URL.
func (s *LocalReviewService) AddScreenshot(ctx context.Context, root, path, page, side, picture string, mark ShotMark, body string) (LocalThread, error) {
	body = strings.TrimSpace(strings.ToValidUTF8(body, ""))
	switch {
	case body == "":
		return LocalThread{}, invalidArgument("write a comment")
	case utf8.RuneCountInString(body) > maxLocalBody:
		return LocalThread{}, invalidArgument(fmt.Sprintf("a comment is at most %d characters", maxLocalBody))
	case side != "before" && side != "after":
		return LocalThread{}, invalidArgument(`side is "before" or "after"`)
	}
	if err := validPage(page); err != nil {
		return LocalThread{}, err
	}

	_, branch, err := s.workspace.branchWorktree(ctx, root, path)
	if err != nil {
		return LocalThread{}, err
	}
	marked, size, err := markPicture(picture, mark)
	if err != nil {
		return LocalThread{}, err
	}
	tip, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return LocalThread{}, toError(err)
	}

	id := feedbackID() + feedbackID()
	file, err := s.workspace.statePath(ctx, root, "review", "shots", id+".png")
	if err != nil {
		return LocalThread{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	threads, place, err := s.readLocked(ctx, root, branch)
	if err != nil {
		return LocalThread{}, err
	}
	if len(threads.Threads) >= maxLocalThreads {
		return LocalThread{}, invalidArgument(fmt.Sprintf("a branch has at most %d comments: delete some", maxLocalThreads))
	}
	if err := writeShot(file, marked); err != nil {
		return LocalThread{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	where := "the whole picture"
	if mark != (ShotMark{}) {
		where = fmt.Sprintf("the area outlined in red: %d by %d pixels, %d from the left and %d from the top", mark.Width, mark.Height, mark.X, mark.Y)
	}
	version := "your branch"
	if side == "before" {
		version = "the main folder, without your changes"
	}
	name := "the start page"
	if page != "" {
		name = page
	}
	thread := LocalThread{
		ID: id, Path: literalLine("screenshot of "+name, maxLocalPath), Side: sideScreenshot, Commit: tip, Body: body, Created: time.Now().UTC(),
		Code: fmt.Sprintf("A %d by %d screenshot of %s. The comment is about %s.\nLook at the picture: %s", size.X, size.Y, version, where, file),
	}
	threads.Threads = append(threads.Threads, thread)

	return thread, writeJSONState(place.path, threads)
}

func writeShot(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}

	return os.WriteFile(file, data, 0o600)
}

// markPicture leest de PNG uit picture en tekent een rode rand om mark.
func markPicture(picture string, mark ShotMark) ([]byte, image.Point, error) {
	bad := invalidArgument("not a screenshot")
	encoded, ok := strings.CutPrefix(picture, "data:image/png;base64,")
	if !ok || base64.StdEncoding.DecodedLen(len(encoded)) > maxImageBytes+2 {
		return nil, image.Point{}, bad
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, image.Point{}, bad
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width*config.Height > maxShotPixels {
		return nil, image.Point{}, bad
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, image.Point{}, bad
	}
	size := source.Bounds().Size()
	if mark == (ShotMark{}) {
		return data, size, nil
	}
	area := image.Rect(mark.X, mark.Y, mark.X+mark.Width, mark.Y+mark.Height)
	if mark.Width <= 0 || mark.Height <= 0 || !area.In(image.Rectangle{Max: size}) {
		return nil, size, invalidArgument("the area is not on the picture")
	}

	canvas := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(canvas, canvas.Bounds(), source, source.Bounds().Min, draw.Src)
	red := image.NewUniform(color.RGBA{R: 255, A: 255})
	// De rand ligt buiten het gebied, zodat die niets bedekt.
	outer := area.Inset(-areaBorder)
	for _, edge := range []image.Rectangle{
		image.Rect(outer.Min.X, outer.Min.Y, outer.Max.X, area.Min.Y),
		image.Rect(outer.Min.X, area.Max.Y, outer.Max.X, outer.Max.Y),
		image.Rect(outer.Min.X, area.Min.Y, area.Min.X, area.Max.Y),
		image.Rect(area.Max.X, area.Min.Y, outer.Max.X, area.Max.Y),
	} {
		draw.Draw(canvas, edge, red, image.Point{}, draw.Src)
	}

	var out bytes.Buffer
	if err := png.Encode(&out, canvas); err != nil {
		return nil, size, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return out.Bytes(), size, nil
}

// removeShot haalt de foto van een weggehaald gesprek weg; is die er niet, dan is er niets te doen.
func (s *LocalReviewService) removeShot(ctx context.Context, root, id string) error {
	file, err := s.workspace.statePath(ctx, root, "review", "shots", id+".png")
	if err != nil {
		return err
	}
	if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}
