package services

import (
	"context"
	"errors"
	"testing"
)

type fakeRun struct {
	command string
	set     bool
	err     error
}

func (f *fakeRun) Command() (string, bool, error) { return f.command, f.set, f.err }
func (f *fakeRun) Set(c string) error             { f.command, f.set = c, true; return f.err }
func (f *fakeRun) Remove() error                  { f.command, f.set = "", false; return f.err }

func replace(answer bool) func(string) bool {
	return func(string) bool { return answer }
}

func TestAutostartStandaardUit(t *testing.T) {
	t.Parallel()

	service := NewAutostartService(&fakeRun{}, `"a.exe" --minimized`, nil)

	status, err := service.Status(context.Background())
	if err != nil || !status.Supported || status.Enabled {
		t.Fatalf("status = %+v, err = %v", status, err)
	}
}

func TestAutostartAanEnUit(t *testing.T) {
	t.Parallel()

	run := &fakeRun{}
	service := NewAutostartService(run, `"a.exe" --minimized`, nil)
	ctx := context.Background()

	if err := service.SetEnabled(ctx, true); err != nil {
		t.Fatal(err)
	}
	if run.command != `"a.exe" --minimized` {
		t.Errorf("opdracht = %q", run.command)
	}
	if status, _ := service.Status(ctx); !status.Enabled {
		t.Error("hoort aan te staan")
	}

	if err := service.SetEnabled(ctx, false); err != nil {
		t.Fatal(err)
	}
	if status, _ := service.Status(ctx); status.Enabled {
		t.Error("hoort uit te staan")
	}
}

func TestAutostartNietBeschikbaar(t *testing.T) {
	t.Parallel()

	for name, service := range map[string]*AutostartService{
		"geen opdracht": NewAutostartService(&fakeRun{}, "", nil),
		"geen register": NewAutostartService(nil, "x", nil),
	} {
		status, err := service.Status(context.Background())
		if err != nil || status.Supported {
			t.Errorf("%s: status = %+v, err = %v", name, status, err)
		}

		var appErr *Error
		if err := service.SetEnabled(context.Background(), true); !errors.As(err, &appErr) || appErr.Code != CodeUnsupported {
			t.Errorf("%s: SetEnabled gaf %v", name, err)
		}
	}
}

func TestAutostartRefresh(t *testing.T) {
	t.Parallel()

	want := `"new\a.exe" --minimized`

	uit := &fakeRun{}
	if err := NewAutostartService(uit, want, replace(true)).Refresh(); err != nil || uit.set {
		t.Errorf("uit moet uit blijven: set=%v err=%v", uit.set, err)
	}

	oud := &fakeRun{command: `"old\a.exe" --minimized`, set: true}
	if err := NewAutostartService(oud, want, replace(true)).Refresh(); err != nil || oud.command != want {
		t.Errorf("pad hoort bijgewerkt: %q err=%v", oud.command, err)
	}

	ander := &fakeRun{command: `"other.exe" --minimized`, set: true}
	if err := NewAutostartService(ander, want, replace(false)).Refresh(); err != nil || ander.command == want {
		t.Errorf("een bruikbare opdracht hoort te blijven: %q err=%v", ander.command, err)
	}
}
