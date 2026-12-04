package services

import (
	"context"
	"strings"
	"testing"
)

func TestBrowseImage(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	pointer := "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("a", 64) + "\nsize 4321\n"
	e.commit("logo.png", "oud plaatje")
	e.commit("groot.png", strings.Repeat("x", maxImageBytes+1))
	e.commit("lfs.png", pointer)
	e.commit("tekst.txt", "geen plaatje")
	hash := e.rev("HEAD")
	e.write("logo.png", "nieuw plaatje")

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	image, err := service.Image(ctx, e.root, hash, "logo.png")
	if err != nil || image.Mime != "image/png" || image.Size != 11 || !strings.HasPrefix(image.DataURL, "data:image/png;base64,") || decode(t, image.DataURL) != "oud plaatje" {
		t.Errorf("image = %+v, %v", image, err)
	}
	image, err = service.WorkingImage(ctx, e.root, "logo.png")
	if err != nil || image.Size != 13 || decode(t, image.DataURL) != "nieuw plaatje" {
		t.Errorf("working image = %+v, %v", image, err)
	}

	large := ImageContent{Mime: "image/png", Size: maxImageBytes + 1, TooLarge: true}
	missing := ImageContent{Mime: "image/png", Size: 4321, LFSMissing: true}
	for path, want := range map[string]ImageContent{"groot.png": large, "lfs.png": missing} {
		if got, err := service.Image(ctx, e.root, hash, path); err != nil || got != want {
			t.Errorf("Image(%s) = %+v, %v, want %+v", path, got, err, want)
		}
		if got, err := service.WorkingImage(ctx, e.root, path); err != nil || got != want {
			t.Errorf("WorkingImage(%s) = %+v, %v, want %+v", path, got, err, want)
		}
	}

	_, err = service.Image(ctx, e.root, hash, "tekst.txt")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.WorkingImage(ctx, e.root, "tekst.txt")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.Image(ctx, e.root, "HEAD", "logo.png")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.Image(ctx, e.root, hash, "../buiten.png")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.WorkingImage(ctx, e.root, "../buiten.png")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.Image(ctx, e.root, hash, "weg.png")
	assertCode(t, err, CodeNotFound)

	// Wat git niet volgt, komt niet uit de werkmap.
	e.write("los.png", "niet gevolgd")
	_, err = service.WorkingImage(ctx, e.root, "los.png")
	assertCode(t, err, CodeNotFound)
}
