package services

import (
	"context"
	"errors"
	"testing"

	"git-client-mx/internal/voice"
)

type fakeSpeech struct {
	installed  bool
	installing bool
	err        error
	text       string
}

func (f *fakeSpeech) Installed() bool                        { return f.installed }
func (f *fakeSpeech) Progress() (done, total int64, on bool) { return 5, 10, f.installing }
func (f *fakeSpeech) Install(context.Context) error          { return f.err }
func (f *fakeSpeech) Remove() error                          { return f.err }
func (f *fakeSpeech) Transcribe(context.Context, []byte, string) (string, error) {
	return f.text, f.err
}

func codeOf(t *testing.T, err error) string {
	t.Helper()

	var serviceErr *Error
	if !errors.As(err, &serviceErr) {
		t.Fatalf("error %v is not a *Error", err)
	}

	return serviceErr.Code
}

func TestVoiceWithoutAnEngineIsUnsupported(t *testing.T) {
	service := NewVoiceService(nil)

	status, err := service.Status(context.Background())
	if err != nil || status.Supported {
		t.Fatalf("Status() = %+v, %v; want unsupported", status, err)
	}

	if code := codeOf(t, service.Install(context.Background())); code != CodeUnsupported {
		t.Errorf("Install code = %s", code)
	}
	if _, err := service.Transcribe(context.Background(), nil, "auto"); codeOf(t, err) != CodeUnsupported {
		t.Errorf("Transcribe error = %v", err)
	}
}

func TestVoiceStatus(t *testing.T) {
	service := NewVoiceService(&fakeSpeech{installed: true, installing: true})

	status, err := service.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := VoiceStatus{Supported: true, Installed: true, Installing: true, Done: 5, Total: 10}
	if status != want {
		t.Errorf("Status() = %+v, want %+v", status, want)
	}
}

func TestVoiceErrorsGetACode(t *testing.T) {
	cases := []struct {
		err  error
		code string
	}{
		{voice.ErrBusy, CodeVoiceBusy},
		{voice.ErrChecksum, CodeVoiceChecksum},
		{context.Canceled, CodeCancelled},
		{errors.New("no network"), CodeVoiceDownload},
	}

	for _, c := range cases {
		service := NewVoiceService(&fakeSpeech{err: c.err})

		if code := codeOf(t, service.Install(context.Background())); code != c.code {
			t.Errorf("Install(%v) code = %s, want %s", c.err, code, c.code)
		}
	}
}

func TestVoiceTranscribeErrorsGetACode(t *testing.T) {
	cases := []struct {
		err  error
		code string
	}{
		{voice.ErrNotInstalled, CodeVoiceNotInstalled},
		{voice.ErrBadAudio, CodeInvalidArgument},
		{voice.ErrBadLanguage, CodeInvalidArgument},
		{context.Canceled, CodeCancelled},
		{errors.New("crash"), CodeVoiceFailed},
	}

	for _, c := range cases {
		service := NewVoiceService(&fakeSpeech{err: c.err})

		_, err := service.Transcribe(context.Background(), nil, "auto")
		if code := codeOf(t, err); code != c.code {
			t.Errorf("Transcribe(%v) code = %s, want %s", c.err, code, c.code)
		}
	}

	service := NewVoiceService(&fakeSpeech{text: "hello"})
	if text, err := service.Transcribe(context.Background(), nil, "auto"); err != nil || text != "hello" {
		t.Errorf("Transcribe() = %q, %v", text, err)
	}
}
