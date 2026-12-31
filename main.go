package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha512"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	qr "github.com/skip2/go-qrcode"
	"golang.org/x/crypto/nacl/box"
	"golang.org/x/crypto/nacl/secretbox"
	"golang.org/x/sys/windows"
)

//go:embed web/*
var assets embed.FS

type M map[string]any

const chunk = 1024 * 1024

type req struct {
	Op, IP, Name, ID, Text, Key, Addr, Code string
	Size, Offset                            int64
	X, Y                                    float64
	Delta                                   int
}
type network struct {
	Name, IP, Kind string
	subnet         *net.IPNet
	priority       int
}

func interfaces() []network {
	list := []network{}
	kinds := adapterTypes()
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			k := strings.ToLower(i.Name)
			p := 2
			for _, s := range []string{"wlan", "wi-fi", "无线", "本地连接*", "热点"} {
				if strings.Contains(k, s) {
					p = 0
				}
			}
			for _, s := range []string{"virtual", "vmware", "vethernet", "vpn", "tap", "wsl", "docker"} {
				if strings.Contains(k, s) {
					p = 9
				}
			}
			list = append(list, network{i.Name, n.IP.String(), kinds[i.Index], n, p})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].priority < list[j].priority })
	return list
}
func token(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }

type peer struct {
	Name, IP, Code, ID string
	OK                 bool
	last, until        time.Time
	key                [32]byte
	pub                string
	seen               map[[24]byte]bool
}
type hub struct {
	sync.Mutex
	admin, dir, stage string
	usbID, usbPort    string
	last              time.Time
	lan               *http.Server
	net               network
	url, png          string
	pub, priv         *[32]byte
	peer              *peer
	items             []*item
	partial           map[string]*upload
	show              string
	present           bool
	done              chan struct{}
	android           androidState
}

func makeHub(dir, stage string) *hub {
	return &hub{admin: token(32), dir: dir, stage: stage, last: time.Now(), partial: map[string]*upload{}, done: make(chan struct{}, 1)}
}
func (h *hub) reset() {
	h.peer = nil
	h.present = false
	h.show = ""
	for id := range h.partial {
		h.cancel(id)
	}
	for _, v := range h.items {
		if v.From == "pc" && v.path != "" {
			os.Remove(v.path)
		}
	}
	h.items = nil
}
func (h *hub) detach() {
	if h.peer != nil && h.peer.OK {
		h.reset()
	} else {
		h.peer = nil
	}
	h.identity()
}
func (h *hub) stop() {
	h.usbEnd()
	if h.lan != nil {
		go h.lan.Close()
		h.lan = nil
	}
	h.url = ""
	h.png = ""
	h.reset()
}
func (h *hub) identity() {
	h.pub, h.priv, _ = box.GenerateKey(rand.Reader)
	data, _ := qr.Encode(h.url+"#"+hex.EncodeToString(h.pub[:]), qr.Medium, 400)
	h.png = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}
func (h *hub) start(n network) error {
	if h.lan != nil {
		return errors.New("请先关闭当前连接")
	}
	l, e := net.Listen("tcp4", n.IP+":0")
	if e != nil {
		return e
	}
	h.net = n
	h.url = "http://" + l.Addr().String() + "/"
	h.identity()
	h.lan = server(h.handler(false, l.Addr().String(), n.subnet))
	go h.lan.Serve(l)
	return nil
}
func server(f http.Handler) *http.Server {
	return &http.Server{Handler: f, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 65 * time.Second, IdleTimeout: 25 * time.Second, MaxHeaderBytes: 8192}
}
func (h *hub) handler(local bool, host string, subnet *net.IPNet) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if r.Host != host || (!local && !subnet.Contains(net.ParseIP(ip))) || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host) {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; object-src 'none'")
		if r.Method == "GET" {
			path := r.URL.Path
			if path == "/" {
				path = "/index.html"
			} else if path != "/app.js" && path != "/style.css" && path != "/nacl-fast.min.js" && path != "/logo.svg" {
				http.NotFound(w, r)
				return
			}
			b, _ := assets.ReadFile("web" + path)
			if path == "/index.html" {
				mode := "pc"
				if !local {
					h.Lock()
					mode = hex.EncodeToString(h.pub[:])
					h.Unlock()
				}
				b = bytes.ReplaceAll(b, []byte("__MODE__"), []byte(mode))
			}
			typ := map[string]string{".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".svg": "image/svg+xml"}
			w.Header().Set("Content-Type", typ[filepath.Ext(path)])
			w.Write(b)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api" || r.Header.Get("X-NearLink") != "1" {
			w.WriteHeader(403)
			return
		}
		if local && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(h.admin)) != 1 {
			w.WriteHeader(403)
			return
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, chunk+32768))
		if e != nil {
			w.WriteHeader(413)
			return
		}
		var nonce [24]byte
		var shared [32]byte
		var client string
		if !local {
			client = r.Header.Get("X-Peer")
			pk, e := hex.DecodeString(client)
			if e != nil || len(pk) != 32 || len(b) < 40 || b[0] != 0 {
				w.WriteHeader(403)
				return
			}
			copy(nonce[:], b)
			h.Lock()
			if h.lan == nil || h.url != "http://"+host+"/" {
				h.Unlock()
				w.WriteHeader(403)
				return
			}
			priv := h.priv
			p := h.peer
			h.Unlock()
			if p != nil && p.pub == client {
				shared = p.key
			} else {
				if p != nil {
					w.WriteHeader(409)
					return
				}
				pub, _ := ecdh.X25519().NewPublicKey(pk)
				sk, _ := ecdh.X25519().NewPrivateKey(priv[:])
				if _, e := sk.ECDH(pub); e != nil {
					w.WriteHeader(403)
					return
				}
				box.Precompute(&shared, (*[32]byte)(pk), priv)
			}
			var ok bool
			b, ok = secretbox.Open(nil, b[24:], &nonce, &shared)
			if !ok {
				w.WriteHeader(403)
				return
			}
		}
		head, data, found := bytes.Cut(b, []byte{'\n'})
		var a req
		if !found || len(head) > 30000 || len(data) > chunk || json.Unmarshal(head, &a) != nil {
			w.WriteHeader(400)
			return
		}
		var result any
		var payload []byte
		if local && a.Op == "android" {
			result, e = h.android.run(a)
		} else {
			h.Lock()
			if local {
				h.last = time.Now()
			} else {
				if h.lan == nil || h.url != "http://"+host+"/" {
					h.Unlock()
					w.WriteHeader(403)
					return
				}
				if h.peer == nil && a.Op == "join" && len(a.Name) <= 80 {
					switch a.Name {
					case "Android 手机", "iPhone", "iPad", "HarmonyOS 设备":
					default:
						a.Name = "手机浏览器"
					}
					var k [32]byte
					pk, _ := hex.DecodeString(client)
					box.Precompute(&k, (*[32]byte)(pk), h.priv)
					if k == shared {
						sum := sha512.Sum512(k[:])
						code := (int(sum[0])*65536 + int(sum[1])*256 + int(sum[2])) % 1000000
						h.peer = &peer{Name: a.Name, IP: ip, Code: fmt.Sprintf("%06d", code), ID: token(12), last: time.Now(), key: k, pub: client, seen: map[[24]byte]bool{}}
					}
				}
				p := h.peer
				if p == nil || p.pub != client || p.IP != ip || p.key != shared || p.seen[nonce] || len(p.seen) >= 500000 {
					h.Unlock()
					w.WriteHeader(403)
					return
				}
				p.seen[nonce] = true
				p.last = time.Now()
				if !p.OK && a.Op != "state" && a.Op != "join" && a.Op != "leave" {
					h.Unlock()
					w.WriteHeader(403)
					return
				}
			}
			result, payload, e = h.action(local, a, data)
			if e == nil {
				head, _ = json.Marshal(result)
			}
			h.Unlock()
		}
		if e != nil {
			result = M{"error": e.Error()}
		}
		if e != nil || local && a.Op == "android" {
			head, _ = json.Marshal(result)
		}
		out := append(append(head, '\n'), payload...)
		if !local {
			nonce[0] = 1
			out = secretbox.Seal(nil, out, &nonce, &shared)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(out)
	})
}
func (h *hub) action(pc bool, a req, data []byte) (any, []byte, error) {
	p := h.peer
	allowed := p != nil && p.OK && time.Now().Before(p.until)
	if a.Op == "state" || a.Op == "join" {
		s := M{"slow": h.net.Kind == "bt", "peer": p, "control": allowed, "present": h.present, "show": h.show}
		if pc {
			s["url"] = h.url
			s["usb"] = h.usbID != ""
			s["kind"] = h.net.Kind
			s["qr"] = h.png
			s["dir"] = h.dir
			s["ip"] = h.net.IP
			s["adapter"] = h.net.Name
			s["android"] = h.android.status()
		}
		if p != nil {
			s["seconds"] = max(0, int(time.Until(p.until).Seconds()))
			s["idle"] = int(time.Since(p.last).Seconds())
		}
		if pc || p != nil && p.OK {
			s["items"] = h.items
		}
		return s, nil, nil
	}
	if pc {
		switch a.Op {
		case "usb":
			return nil, nil, h.usbStart(a.ID)
		case "btSettings":
			return nil, nil, launchWindows("rundll32.exe", "url.dll,FileProtocolHandler", "ms-settings:bluetooth")
		case "btFiles":
			return nil, nil, launchWindows("fsquirt.exe")
		case "suspend":
			if p != nil {
				p.until = time.Time{}
			}
			h.last = time.Now().Add(-88 * time.Second)
			return nil, nil, nil
		case "networks":
			return interfaces(), nil, nil
		case "start":
			for _, n := range interfaces() {
				if n.IP == a.IP {
					return nil, nil, h.start(n)
				}
			}
			return nil, nil, errors.New("网络已变化，请刷新网卡")
		case "stop":
			h.stop()
			return nil, nil, nil
		case "exit":
			h.stop()
			select {
			case h.done <- struct{}{}:
			default:
			}
			return nil, nil, nil
		case "folder":
			root, _ := windows.GetWindowsDirectory()
			c := exec.Command(filepath.Join(root, "explorer.exe"), h.dir)
			err := c.Start()
			if err == nil {
				go c.Wait()
			}
			return nil, nil, err
		case "accept", "reject", "control", "revoke":
			if p == nil || p.ID != a.ID {
				return nil, nil, errors.New("配对请求已失效")
			}
			switch a.Op {
			case "accept":
				p.OK = true
			case "reject":
				h.detach()
			case "control":
				if p.OK && !allowed {
					p.until = time.Now().Add(10 * time.Minute)
				}
			case "revoke":
				p.until = time.Time{}
			}
			return nil, nil, nil
		case "show":
			if a.ID != "" && (!h.present || h.find(a.ID) == nil || !h.find(a.ID).Display) {
				return nil, nil, errors.New("请先在手机开启展示模式，并选择图片或文字")
			}
			h.show = a.ID
			return nil, nil, nil
		}
	} else {
		switch a.Op {
		case "leave":
			h.detach()
			return nil, nil, nil
		case "present":
			h.present = a.Key == "on"
			h.show = ""
			return nil, nil, nil
		case "frame", "input":
			if !allowed {
				return nil, nil, errors.New("请先在电脑允许控制")
			}
			if a.Op == "input" {
				return nil, nil, sendInput(a)
			}
			return h.frame(p)
		}
	}
	return h.files(pc, a, data)
}
func (h *hub) tick() {
	h.Lock()
	defer h.Unlock()
	if time.Since(h.last) > 100*time.Second {
		select {
		case h.done <- struct{}{}:
		default:
		}
		return
	}
	if p := h.peer; p != nil {
		if time.Since(p.last) > 30*time.Second || time.Now().Before(p.until) && emergency() {
			p.until = time.Time{}
		}
		if time.Since(p.last) > 15*time.Minute || !p.OK && time.Since(p.last) > 20*time.Second {
			h.detach()
		}
	}
	for id, u := range h.partial {
		if time.Since(u.last) > 5*time.Minute {
			h.cancel(id)
		}
	}
}
func run() error {
	dpi()
	downloads, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err != nil {
		return err
	}
	dir := filepath.Join(downloads, "近连收件箱")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	stage, e := os.MkdirTemp("", "NearLink-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	h := makeHub(dir, stage)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	admin := server(h.handler(true, l.Addr().String(), nil))
	go admin.Serve(l)
	url := "http://" + l.Addr().String() + "/#" + h.admin
	if e = launchWindows("rundll32.exe", "url.dll,FileProtocolHandler", url); e != nil {
		return e
	}
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-h.done:
			h.Lock()
			h.stop()
			h.Unlock()
			h.android.close()
			time.Sleep(180 * time.Millisecond)
			admin.Close()
			return nil
		case <-t.C:
			h.tick()
		}
	}
}
func main() {
	if e := run(); e != nil {
		msg(e.Error())
	}
}
