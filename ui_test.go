package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDashboard(t *testing.T) {
	dir := os.Getenv("NEAR_UI")
	if dir == "" {
		t.Skip()
	}
	dpi()
	h := makeHub(dir, t.TempDir())
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	admin := server(h.handler(true, l.Addr().String(), nil))
	go admin.Serve(l)
	defer admin.Close()
	os.WriteFile(filepath.Join(dir, "local"), []byte(fmt.Sprintf("http://%s/#%s", l.Addr().String(), h.admin)), 0600)
	defer h.stop()
	for range 600 {
		select {
		case <-h.done:
			time.Sleep(time.Second)
			return
		case <-time.After(time.Millisecond * 250):
			h.tick()
		}
		if _, e := os.Stat(filepath.Join(dir, "finish")); e == nil {
			return
		}
	}
}
