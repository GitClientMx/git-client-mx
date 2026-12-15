package services

import (
	"testing"

	"git-client-mx/internal/events"
)

type launchNotifier struct{ events []string }

func (n *launchNotifier) Emit(name string, data any) {
	n.events = append(n.events, name)
	if data != nil {
		panic("the event carries no data: the path must not go through it")
	}
}

func TestLaunchQueueGivesAPathOnceAndTellsTheView(t *testing.T) {
	t.Parallel()

	notifier := &launchNotifier{}
	queue := NewLaunchQueue(notifier)
	service := NewLaunchService(queue)

	if got := service.Take(); got != "" {
		t.Errorf("Take with nothing waiting = %q", got)
	}

	queue.Offer(`C:\code\app`)
	queue.Offer("")
	if len(notifier.events) != 1 || notifier.events[0] != events.NameLaunchOpen {
		t.Errorf("events = %v, want one %s (an empty path says nothing)", notifier.events, events.NameLaunchOpen)
	}

	if got := service.Take(); got != `C:\code\app` {
		t.Errorf("Take = %q", got)
	}
	if got := service.Take(); got != "" {
		t.Errorf("a path is given once; second Take = %q", got)
	}

	queue.Offer("/een")
	queue.Offer("/twee")
	if got := service.Take(); got != "/twee" {
		t.Errorf("the last wish wins: %q", got)
	}
}

func TestLaunchQueueWithoutANotifierStillWorks(t *testing.T) {
	t.Parallel()

	queue := NewLaunchQueue(nil)
	queue.Offer("/x")

	if got := NewLaunchService(queue).Take(); got != "/x" {
		t.Errorf("Take = %q", got)
	}
}
