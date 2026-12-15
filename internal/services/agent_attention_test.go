package services

import (
	"slices"
	"testing"
	"time"
)

type fakeNoticeSettings struct{ muted []string }

func (f *fakeNoticeSettings) MutedNotices() ([]string, error) { return slices.Clone(f.muted), nil }

func (f *fakeNoticeSettings) SetNoticeMuted(kind string, muted bool) error {
	f.muted = slices.DeleteFunc(f.muted, func(k string) bool { return k == kind })
	if muted {
		f.muted = append(f.muted, kind)
	}

	return nil
}

type attentionHarness struct {
	attention *AgentAttention
	settings  *fakeNoticeSettings
	sent      []Notice
	asked     []string
	focused   bool
	now       time.Time
}

func newAttentionHarness() *attentionHarness {
	h := &attentionHarness{settings: &fakeNoticeSettings{}, now: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)}
	h.attention = NewAgentAttention(AttentionOptions{
		Settings: h.settings,
		Send:     func(notice Notice) { h.sent = append(h.sent, notice) },
		Focused:  func() bool { return h.focused },
		Ask:      func(path string) { h.asked = append(h.asked, path) },
	})
	h.attention.now = func() time.Time { return h.now }

	return h
}

func TestAttentionNoticesWhenAnAgentAsks(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()

	h.attention.Prompt("agent-one", `C:\work\agent-one`, PromptWorking)
	h.attention.Prompt("agent-one", `C:\work\agent-one`, PromptIdle)
	h.attention.Prompt("agent-one", `C:\work\agent-one`, PromptAsking)

	if len(h.sent) != 1 || h.sent[0].Kind != AttentionAsking || h.sent[0].Path != `C:\work\agent-one` {
		t.Fatalf("sent = %+v, want one asking notice for the worktree", h.sent)
	}
}

func TestAttentionNoticesDoneAndBlockedFromReportStatus(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()

	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentWorking})
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentDone, Message: "tests pass"})
	h.attention.Status(`C:\work\b`, AgentStatus{State: AgentBlocked, Message: "need a key"})

	if len(h.sent) != 2 || h.sent[0].Kind != AttentionDone || h.sent[0].Body != "tests pass" || h.sent[1].Kind != AttentionBlocked {
		t.Fatalf("sent = %+v", h.sent)
	}
}

func TestAttentionCountsTheHookAndReportStatusAsOneQuestion(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()

	h.attention.Prompt("a", `C:\work\a`, PromptAsking)
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentWaiting, Message: "which database?"})
	if len(h.sent) != 1 {
		t.Fatalf("%d notices within the repeat window, want 1", len(h.sent))
	}

	h.now = h.now.Add(attentionRepeat + time.Second)
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentWaiting, Message: "which database?"})
	if len(h.sent) != 2 {
		t.Fatalf("%d notices after the window, want 2", len(h.sent))
	}
}

func TestAttentionOpensTheQuestionAlsoWhenTheWindowIsInFront(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()
	h.focused = true

	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentWaiting, Message: "which database?"})
	if len(h.asked) != 1 || h.asked[0] != `C:\work\a` {
		t.Fatalf("asked = %v, want the worktree of the question", h.asked)
	}
	if len(h.sent) != 0 {
		t.Fatalf("sent = %+v, want no notice while the window is in front", h.sent)
	}

	// Alleen een vraag via report_status heeft een question-dossier met die vraag erin.
	h.attention.Status(`C:\work\b`, AgentStatus{State: AgentWorking})
	h.attention.Status(`C:\work\b`, AgentStatus{State: AgentDone})
	h.attention.Status(`C:\work\b`, AgentStatus{State: AgentBlocked})
	h.attention.Prompt("c", `C:\work\c`, PromptAsking)
	if len(h.asked) != 1 {
		t.Fatalf("asked = %v, want only the question", h.asked)
	}
}

func TestAttentionDoesNotOpenTheQuestionWhenAskingIsOffOrPaused(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()

	if err := h.attention.SetNotice(AttentionAsking, false); err != nil {
		t.Fatal(err)
	}
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentWaiting})
	if err := h.attention.SetNotice(AttentionAsking, true); err != nil {
		t.Fatal(err)
	}

	h.attention.PauseUntil(h.now.Add(time.Hour))
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentWaiting})
	if len(h.asked) != 0 {
		t.Fatalf("asked = %v, want nothing while asking is off or paused", h.asked)
	}

	h.attention.PauseUntil(time.Time{})
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentWaiting})
	if len(h.asked) != 1 {
		t.Fatalf("asked = %v, want the question once both are back on", h.asked)
	}
}

func TestAttentionStaysQuietWhenTheWindowIsInFrontOrTheKindIsOff(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()

	h.focused = true
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentDone})
	h.focused = false
	if err := h.attention.SetNotice(AttentionDone, false); err != nil {
		t.Fatal(err)
	}
	h.attention.Status(`C:\work\b`, AgentStatus{State: AgentDone})
	if len(h.sent) != 0 {
		t.Fatalf("sent = %+v, want nothing", h.sent)
	}

	h.attention.Status(`C:\work\b`, AgentStatus{State: AgentBlocked})
	if len(h.sent) != 1 {
		t.Fatalf("a kind that is still on must notify: %+v", h.sent)
	}
}

func TestAttentionPauseSilencesEveryKindUntilTheEnd(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()
	until := h.now.Add(time.Hour)

	h.attention.PauseUntil(until)
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentDone})
	h.attention.Status(`C:\work\b`, AgentStatus{State: AgentBlocked})
	if len(h.sent) != 0 {
		t.Fatalf("sent = %+v during the pause, want nothing", h.sent)
	}
	if got := h.attention.PausedUntil(); !got.Equal(until) {
		t.Fatalf("PausedUntil = %v, want %v", got, until)
	}

	h.now = until.Add(time.Second)
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentDone})
	if len(h.sent) != 1 {
		t.Fatalf("sent = %+v after the pause, want the notice back", h.sent)
	}
	if got := h.attention.PausedUntil(); !got.IsZero() {
		t.Fatalf("PausedUntil = %v after the end, want zero", got)
	}
}

func TestAttentionResumeEndsThePauseEarly(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()

	h.attention.PauseUntil(h.now.Add(time.Hour))
	h.attention.PauseUntil(time.Time{})
	h.attention.Status(`C:\work\a`, AgentStatus{State: AgentDone})

	if len(h.sent) != 1 {
		t.Fatalf("sent = %+v after resuming, want 1", h.sent)
	}
}

func TestAgentStatusesCountWaitingAndBlocked(t *testing.T) {
	t.Parallel()

	statuses := NewAgentStatuses(nil)
	statuses.set(`C:\work\a`, AgentWaiting, "which database?")
	statuses.set(`C:\work\b`, AgentWaiting, "ok?")
	statuses.set(`C:\work\c`, AgentBlocked, "need a key")
	statuses.set(`C:\work\d`, AgentDone, "")
	statuses.set(`C:\work\e`, AgentWorking, "")
	// Een nieuwe melding van dezelfde agent vervangt de vorige.
	statuses.set(`C:\work\b`, AgentWorking, "")

	waiting, blocked := statuses.Counts()
	if waiting != 1 || blocked != 1 {
		t.Fatalf("Counts = %d waiting, %d blocked, want 1 and 1", waiting, blocked)
	}
}

func TestAttentionNoticesTheQueue(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()

	h.attention.Queue(QueueItem{Branch: "agent/one", State: QueueTesting})
	h.attention.Queue(QueueItem{Branch: "agent/one", State: QueueReady})
	h.attention.Queue(QueueItem{Branch: "agent/two", State: QueueFailed, Error: "tests failed"})

	if len(h.sent) != 2 || h.sent[0].Path != "" || h.sent[1].Body != "tests failed" {
		t.Fatalf("sent = %+v", h.sent)
	}
}

func TestAttentionSettingsListEveryKind(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()
	if err := h.attention.SetNotice(AttentionQueue, false); err != nil {
		t.Fatal(err)
	}

	got, err := h.attention.Notices()
	if err != nil {
		t.Fatal(err)
	}
	want := []AttentionSetting{{AttentionAsking, true}, {AttentionDone, true}, {AttentionBlocked, true}, {AttentionQueue, false}, {AttentionSemantic, true}, {AttentionScheduled, true}, {AttentionStuck, true}}
	if !slices.Equal(got, want) {
		t.Errorf("Notices() = %+v, want %+v", got, want)
	}

	if err := h.attention.SetNotice("bogus", true); err == nil {
		t.Error("an unknown kind must be refused")
	}
}

func TestAttentionNoticesAnAgentThatLooksStuckUnlessTheKindIsOff(t *testing.T) {
	t.Parallel()

	h := newAttentionHarness()

	h.attention.Stuck("agent-one", `C:\work\agent-one`, "The same step 5 times in a row: Bash: go test")
	if len(h.sent) != 1 || h.sent[0].Kind != AttentionStuck || h.sent[0].Title != "agent-one looks stuck" ||
		h.sent[0].Path != `C:\work\agent-one` || h.sent[0].Body != "The same step 5 times in a row: Bash: go test" {
		t.Fatalf("sent = %+v", h.sent)
	}

	if err := h.attention.SetNotice(AttentionStuck, false); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(time.Hour)
	h.attention.Stuck("agent-two", `C:\work\agent-two`, "No progress")
	if len(h.sent) != 1 {
		t.Errorf("a muted kind still sent: %+v", h.sent)
	}
}

func TestAttentionDoesNothingWithoutASender(t *testing.T) {
	t.Parallel()

	attention := NewAgentAttention(AttentionOptions{Settings: &fakeNoticeSettings{}})
	attention.Status(`C:\work\a`, AgentStatus{State: AgentDone})
}
