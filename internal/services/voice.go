package services

import (
	"context"
	"errors"

	"git-client-mx/internal/voice"
)

// Foutcodes van VoiceService.
const (
	// CodeVoiceNotInstalled: de spraakherkenning is nog niet geïnstalleerd; Install doet dat.
	CodeVoiceNotInstalled = "voice_not_installed"
	// CodeVoiceDownload: whisper-cli of het model kon niet worden opgehaald; de detail zegt waarom.
	CodeVoiceDownload = "voice_download"
	// CodeVoiceChecksum: een gedownload bestand heeft niet de verwachte hash; het is weggegooid.
	CodeVoiceChecksum = "voice_checksum"
	// CodeVoiceBusy: er loopt al een installatie.
	CodeVoiceBusy = "voice_busy"
	// CodeVoiceFailed: whisper-cli faalde op een opname.
	CodeVoiceFailed = "voice_failed"
)

// SpeechEngine is wat VoiceService van de spraakherkenning nodig heeft; voice.Engine is hem.
type SpeechEngine interface {
	Installed() bool
	Progress() (done, total int64, installing bool)
	Install(ctx context.Context) error
	Remove() error
	Transcribe(ctx context.Context, wav []byte, language string) (string, error)
}

// VoiceStatus is wat de app over dicteren laat zien.
type VoiceStatus struct {
	// Supported: deze build kan dicteren (Windows x64, met venster).
	Supported bool `json:"supported"`
	// Installed: whisper-cli en het model staan klaar.
	Installed bool `json:"installed"`
	// Installing: er loopt een installatie; Done en Total zijn de bytes binnen en in totaal.
	Installing bool  `json:"installing"`
	Done       int64 `json:"done"`
	Total      int64 `json:"total"`
}

// VoiceService laat de gebruiker in een tekstveld of een terminal spreken: de opname wordt op
// de machine zelf omgezet in tekst met whisper.cpp, zonder dat de audio de computer verlaat.
type VoiceService struct {
	engine SpeechEngine
}

// NewVoiceService maakt een VoiceService. Met een nil engine is dicteren niet beschikbaar.
func NewVoiceService(engine SpeechEngine) *VoiceService {
	return &VoiceService{engine: engine}
}

// Status zegt of dicteren kan, en of het al is geïnstalleerd.
func (s *VoiceService) Status(_ context.Context) (VoiceStatus, error) {
	if s.engine == nil {
		return VoiceStatus{}, nil
	}

	done, total, installing := s.engine.Progress()

	return VoiceStatus{Supported: true, Installed: s.engine.Installed(), Installing: installing, Done: done, Total: total}, nil
}

// Install haalt de spraakherkenning op (ongeveer 200 MB) en controleert hem. Dit duurt even; Status
// meldt de voortgang. Het annuleren van de aanroep stopt de download.
func (s *VoiceService) Install(ctx context.Context) error {
	if s.engine == nil {
		return unsupportedVoice()
	}

	err := s.engine.Install(ctx)

	switch {
	case err == nil:
		return nil
	case errors.Is(err, voice.ErrBusy):
		return &Error{Code: CodeVoiceBusy}
	case errors.Is(err, voice.ErrChecksum):
		return &Error{Code: CodeVoiceChecksum}
	case errors.Is(err, context.Canceled):
		return &Error{Code: CodeCancelled}
	}

	return &Error{Code: CodeVoiceDownload, Detail: err.Error()}
}

// Remove haalt de spraakherkenning weer weg.
func (s *VoiceService) Remove(_ context.Context) error {
	if s.engine == nil {
		return unsupportedVoice()
	}

	if err := s.engine.Remove(); err != nil {
		if errors.Is(err, voice.ErrBusy) {
			return &Error{Code: CodeVoiceBusy}
		}

		return toError(err)
	}

	return nil
}

// Transcribe zet een opname om in tekst. wav is 16 kHz mono 16 bit WAV; language is "auto" of
// een taalcode als "nl". Een opname zonder spraak geeft een lege tekst.
func (s *VoiceService) Transcribe(ctx context.Context, wav []byte, language string) (string, error) {
	if s.engine == nil {
		return "", unsupportedVoice()
	}

	text, err := s.engine.Transcribe(ctx, wav, language)

	switch {
	case err == nil:
		return text, nil
	case errors.Is(err, voice.ErrNotInstalled):
		return "", &Error{Code: CodeVoiceNotInstalled}
	case errors.Is(err, voice.ErrBadAudio), errors.Is(err, voice.ErrBadLanguage):
		return "", invalidArgument(err.Error())
	case errors.Is(err, context.Canceled):
		return "", &Error{Code: CodeCancelled}
	}

	return "", &Error{Code: CodeVoiceFailed, Detail: err.Error()}
}

func unsupportedVoice() error {
	return &Error{Code: CodeUnsupported, Detail: "dictation is only possible in the desktop app on Windows"}
}
