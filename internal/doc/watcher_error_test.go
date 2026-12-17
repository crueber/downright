package doc

import (
	"errors"
	"testing"
)

func TestWatcherErrorHook(t *testing.T) {
	mgr := NewManager("", nil)
	defer mgr.CloseAll()
	if err := mgr.WatcherError(); err != nil {
		t.Fatalf("WatcherError() = %v, want nil on healthy manager", err)
	}

	var handled []error
	mgr.SetWatcherErrorHandler(func(err error) { handled = append(handled, err) })
	boom := errors.New("watcher boom")
	mgr.reportWatcherError(boom)
	if !errors.Is(mgr.WatcherError(), boom) {
		t.Fatalf("WatcherError() = %v, want boom", mgr.WatcherError())
	}
	if len(handled) != 1 || !errors.Is(handled[0], boom) {
		t.Fatalf("handler calls = %v, want [boom]", handled)
	}

	// Installing a handler after an error has been recorded surfaces it immediately.
	mgr2 := NewManager("", nil)
	defer mgr2.CloseAll()
	mgr2.reportWatcherError(boom)
	var late error
	mgr2.SetWatcherErrorHandler(func(err error) { late = err })
	if !errors.Is(late, boom) {
		t.Fatalf("late handler error = %v, want boom", late)
	}
}
