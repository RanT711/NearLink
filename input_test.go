package main

import (
	"github.com/lxn/win"
	"testing"
	"time"
	"unsafe"
)

func TestInput(t *testing.T) {
	old := injectEvents
	oldPos := positionCursor
	defer func() { injectEvents = old; positionCursor = oldPos }()
	count := 0
	injectEvents = func(n uint32, ptr unsafe.Pointer, size int32) uint32 {
		if size != 40 {
			t.Errorf("Windows x64 INPUT size %d", size)
		}
		if *(*uint32)(ptr) == win.INPUT_KEYBOARD {
			keys := unsafe.Slice((*win.KEYBD_INPUT)(ptr), n)
			for i := 0; i < len(keys); i += 2 {
				if keys[i].Ki.DwFlags|2 != keys[i+1].Ki.DwFlags {
					t.Error("missing key up")
				}
			}
		}
		count += int(n)
		return n
	}
	positionCursor = func(x, y int32) bool { return x >= 0 && y >= 0 }
	h := makeHub(t.TempDir(), t.TempDir())
	h.peer = &peer{OK: true, ID: "test", last: time.Now()}
	call := func(r req) error { _, _, e := h.action(false, r, nil); return e }
	in := req{Op: "input", Key: "type", Text: "近连🙂"}
	if call(in) == nil || count != 0 {
		t.Fatal("accepted before grant")
	}
	h.action(true, req{Op: "control", ID: "test"}, nil)
	if call(in) != nil || count != 8 {
		t.Fatal("unicode")
	}
	for _, key := range []string{"enter", "rightClick", "double", "tap", "scroll"} {
		if e := call(req{Op: "input", Key: key, X: .5, Y: .5}); e != nil {
			t.Fatal(e)
		}
	}
	if count != 19 {
		t.Fatal(count)
	}
	h.action(true, req{Op: "suspend"}, nil)
	if call(in) == nil {
		t.Error("input allowed after suspend")
	}
	h.action(true, req{Op: "control", ID: "test"}, nil)
	h.peer.last = time.Now().Add(-time.Minute)
	h.tick()
	if call(in) == nil {
		t.Error("stale session")
	}
}
