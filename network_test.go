package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/nacl/box"
	"golang.org/x/crypto/nacl/secretbox"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Opt in with the serial of an authorized test phone and the chosen WLAN IP.
// nc only transports synthetic encrypted payloads. No files are read from the device.
func TestPhone(t *testing.T) {
	serial := os.Getenv("TEST_PHONE")
	if serial == "" {
		t.Skip()
	}
	h := makeHub(t.TempDir(), t.TempDir())
	if os.Getenv("TEST_USB") == "1" {
		if e := h.usbStart(serial); e != nil {
			t.Fatal(e)
		}
	} else {
		for _, n := range interfaces() {
			if n.IP == os.Getenv("TEST_HOST") {
				if e := h.start(n); e != nil {
					t.Fatal(e)
				}
			}
		}
	}
	if h.url == "" {
		t.Fatal("interface")
	}
	defer h.stop()
	pub, priv, _ := box.GenerateKey(rand.Reader)
	var k [32]byte
	box.Precompute(&k, h.pub, priv)
	call := func(a req, data []byte) (M, []byte) {
		t.Helper()
		b, _ := json.Marshal(a)
		b = append(append(b, 10), data...)
		var nonce [24]byte
		rand.Read(nonce[1:])
		packet := secretbox.Seal(nonce[:], b, &nonce, &k)
		r, _ := http.NewRequest("POST", h.url+"api", bytes.NewReader(packet))
		r.Close = true
		r.Header.Set("X-Peer", hex.EncodeToString(pub[:]))
		r.Header.Set("X-NearLink", "1")
		var buf bytes.Buffer
		r.Write(&buf)
		cmd := exec.Command("adb", "-s", serial, "shell", "-T", "(base64 -d; sleep 1) | nc", "-w", "5", "-W", "6", h.net.IP, r.URL.Port(), "| base64")
		cmd.Stdin = strings.NewReader(base64.StdEncoding.EncodeToString(buf.Bytes()) + "\n")
		raw, e := cmd.Output()
		if e != nil {
			t.Fatal(a.Op, e, string(e.(*exec.ExitError).Stderr))
		}
		raw, e = base64.StdEncoding.DecodeString(string(raw))
		if e != nil {
			t.Fatal(e)
		}
		res, e := http.ReadResponse(bufio.NewReader(bytes.NewReader(raw)), r)
		if e != nil {
			t.Fatal(a.Op, e, len(raw))
		}
		raw, e = io.ReadAll(res.Body)
		if e != nil || res.StatusCode != 200 {
			t.Fatal(a.Op, res.Status, e)
		}
		nonce[0] = 1
		clear, ok := secretbox.Open(nil, raw, &nonce, &k)
		if !ok {
			t.Fatal("bad packet")
		}
		header, payload, _ := bytes.Cut(clear, []byte{10})
		var m M
		json.Unmarshal(header, &m)
		if m["error"] != nil {
			t.Fatal(a.Op, m)
		}
		return m, payload
	}
	call(req{Op: "join", Name: "Android test"}, nil)
	h.Lock()
	if h.peer == nil || h.peer.IP != os.Getenv("TEST_CLIENT") {
		h.Unlock()
		t.Fatal("unexpected client")
	}
	h.peer.OK = true
	dummy := bytes.Repeat([]byte{0}, 65536)
	obj, _, err := h.files(true, req{Op: "init", Name: "sample.bin", Size: int64(len(dummy))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := obj.(M)["id"].(string)
	_, _, err = h.files(true, req{Op: "put", ID: id}, dummy)
	h.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	_, b := call(req{Op: "get", ID: id}, nil)
	if !bytes.Equal(b, dummy) {
		t.Fatal("download mismatch")
	}
	up, _ := call(req{Op: "init", Name: "returned.bin", Size: int64(len(dummy))}, nil)
	call(req{Op: "put", ID: up["id"].(string)}, b)
	check, err := os.ReadFile(h.items[1].path)
	if err != nil || !bytes.Equal(dummy, check) {
		t.Fatal("upload mismatch")
	}
	t.Log(h.net.Name, "Android nc roundtrip", len(check), "bytes")
}
func TestFiles(t *testing.T) {
	h := makeHub(t.TempDir(), t.TempDir())
	for i := range 2 {
		m, _, e := h.files(false, req{Op: "init", Name: "../测试.bin", Size: 4}, nil)
		if e != nil {
			t.Fatal(e)
		}
		id := m.(M)["id"].(string)
		if _, _, e = h.files(false, req{Op: "put", ID: id, Offset: 1}, nil); e == nil {
			t.Fatal("invalid offset allowed")
		}
		if _, _, e = h.files(true, req{Op: "put", ID: id}, nil); e == nil {
			t.Fatal("wrong peer")
		}
		if _, _, e = h.files(false, req{Op: "put", ID: id}, []byte("abcd")); e != nil {
			t.Fatal(e)
		}
		if _, _, e = h.files(false, req{Op: "get", ID: id}, nil); e == nil {
			t.Fatal("inbox exposed")
		}
		v := h.items[i]
		if !strings.HasPrefix(v.path, h.dir) || i == 1 && v.Name != fmt.Sprint("测试 (1).bin") {
			t.Fatal(v)
		}
	}
	h.reset()
	f, _ := os.ReadDir(h.dir)
	if len(f) != 2 {
		t.Fatal(f)
	}
}
