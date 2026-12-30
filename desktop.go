package main

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"math"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/kbinani/screenshot"
	"github.com/lxn/win"
	"golang.org/x/image/draw"
	"golang.org/x/sys/windows"
)

var user = windows.NewLazySystemDLL("user32.dll")
var keystate = user.NewProc("GetAsyncKeyState")

func dpi() { user.NewProc("SetProcessDPIAware").Call() }
func emergency() bool {
	for _, k := range []uintptr{0x11, 0x10, 0x7b} {
		v, _, _ := keystate.Call(k)
		if v&0x8000 == 0 {
			return false
		}
	}
	return true
}
func msg(s string) {
	a, _ := windows.UTF16PtrFromString(s)
	b, _ := windows.UTF16PtrFromString("近连")
	win.MessageBox(0, a, b, win.MB_ICONERROR)
}

var captureLock = make(chan bool, 1)

func (h *hub) frame(p *peer) (any, []byte, error) {
	select {
	case captureLock <- true:
	default:
		return nil, nil, errors.New("屏幕采集中")
	}
	width, quality := 1366, 67
	if h.net.Kind == "bt" {
		width, quality = 720, 45
	}
	h.Unlock()
	defer func() { h.Lock(); <-captureLock }()
	r := screenshot.GetDisplayBounds(0)
	img, e := screenshot.CaptureRect(r)
	if e != nil || r.Empty() {
		return nil, nil, errors.New("暂时无法读取主显示器")
	}
	var pt win.POINT
	win.GetCursorPos(&pt)
	if r.Dx() > width {
		resized := image.NewRGBA(image.Rect(0, 0, width, width*r.Dy()/r.Dx()))
		draw.NearestNeighbor.Scale(resized, resized.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = resized
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, nil, err
	}
	h.Lock()
	ok := h.peer == p && time.Now().Before(p.until)
	h.Unlock()
	if !ok {
		return nil, nil, errors.New("控制已结束")
	}
	return M{"x": float64(int(pt.X)-r.Min.X) / float64(r.Dx()), "y": float64(int(pt.Y)-r.Min.Y) / float64(r.Dy())}, b.Bytes(), nil
}

var keys = map[string]uint16{"enter": 13, "space": 32, "back": 8, "tab": 9, "esc": 27, "left": 37, "up": 38, "right": 39, "down": 40, "pgup": 33, "pgdn": 34, "play": 179, "mute": 173, "louder": 175, "quieter": 174, "delete": 46}

var injectEvents = win.SendInput
var positionCursor = win.SetCursorPos

func sendInput(a req) error {
	bad := errors.New("输入未送达，请检查目标窗口权限")
	mouse := func(flag uint32, d int) bool {
		v := win.MOUSE_INPUT{Type: 0, Mi: win.MOUSEINPUT{DwFlags: flag, MouseData: uint32(d)}}
		return injectEvents(1, unsafe.Pointer(&v), int32(unsafe.Sizeof(v))) == 1
	}
	move := func(x, y float64) bool {
		r := screenshot.GetDisplayBounds(0)
		return positionCursor(int32(max(r.Min.X, min(r.Max.X-1, int(math.Round(x))))), int32(max(r.Min.Y, min(r.Max.Y-1, int(math.Round(y))))))
	}
	switch a.Key {
	case "move":
		var p win.POINT
		if !win.GetCursorPos(&p) || !move(float64(p.X)+a.X, float64(p.Y)+a.Y) {
			return bad
		}
	case "scroll":
		if !mouse(0x800, 120*min(8, max(-8, a.Delta))) {
			return bad
		}
	case "tap", "leftClick", "rightClick", "double":
		if a.Key == "tap" {
			r := screenshot.GetDisplayBounds(0)
			if !move(float64(r.Min.X)+a.X*float64(r.Dx()), float64(r.Min.Y)+a.Y*float64(r.Dy())) {
				return bad
			}
		}
		flag := uint32(2)
		if a.Key == "rightClick" {
			flag = 8
		}
		count := 1
		if a.Key == "double" {
			count = 2
		}
		for range count {
			if !mouse(flag, 0) || !mouse(flag*2, 0) {
				return bad
			}
		}
	default:
		seq := []win.KEYBD_INPUT{}
		add := func(v, scan uint16, flags uint32) {
			for _, f := range []uint32{flags, flags | 2} {
				seq = append(seq, win.KEYBD_INPUT{Type: 1, Ki: win.KEYBDINPUT{WVk: v, WScan: scan, DwFlags: f}})
			}
		}
		if a.Key == "type" && len(a.Text) > 0 && len(a.Text) <= 4000 {
			for _, c := range utf16.Encode([]rune(a.Text)) {
				if c == 10 {
					add(13, 0, 0)
				} else {
					add(0, c, 4)
				}
			}
		} else if v, ok := keys[a.Key]; ok {
			flags := uint32(0)
			if v >= 33 {
				flags = 1
			}
			add(v, 0, flags)
		} else {
			return bad
		}
		if injectEvents(uint32(len(seq)), unsafe.Pointer(&seq[0]), int32(unsafe.Sizeof(seq[0]))) != uint32(len(seq)) {
			return bad
		}
	}
	return nil
}
