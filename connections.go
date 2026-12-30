package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"
)

func adapterTypes() map[int]string {
	kinds := map[int]string{}
	var size uint32 = 16384
	for range 3 {
		data := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&data[0]))
		e := windows.GetAdaptersAddresses(windows.AF_INET, 0, 0, first, &size)
		if e == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if e != nil {
			break
		}
		for a := first; a != nil; a = a.Next {
			k := strings.ToLower(windows.UTF16PtrToString(a.Description) + " " + windows.UTF16PtrToString(a.FriendlyName))
			for _, word := range []string{"bluetooth", "蓝牙", "bthpan"} {
				if strings.Contains(k, word) {
					kinds[int(a.IfIndex)] = "bt"
				}
			}
			for _, word := range []string{"rndis", "remote ndis", "apple mobile device", "usb tether", "usb ethernet", "apple iphone", "usb ncm"} {
				if strings.Contains(k, word) {
					kinds[int(a.IfIndex)] = "usb"
				}
			}
		}
		break
	}
	return kinds
}
func launchWindows(name string, args ...string) error {
	dir, e := windows.GetSystemDirectory()
	if e != nil {
		return e
	}
	cmd := exec.Command(filepath.Join(dir, name), args...)
	if e = cmd.Start(); e == nil {
		go cmd.Wait()
	}
	return e
}
func isUSB(id string) bool {
	if id == "" || strings.HasPrefix(id, "-") || strings.ContainsAny(id, " \t\r\n:") {
		return false
	}
	s, e := adb("", "-s", id, "get-devpath")
	if e == nil && strings.HasPrefix(s, "usb:") {
		return true
	}
	serial, e := adb("", "-d", "get-serialno")
	return e == nil && serial == id
}
func (h *hub) usbStart(id string) error {
	if h.lan != nil {
		return errors.New("请先结束现有连接")
	}
	if !isUSB(id) {
		return errors.New("未检测到已授权的 USB 设备，请检查数据线和 USB 调试")
	}
	n := network{Name: "USB 直连", IP: "127.0.0.1", subnet: &net.IPNet{IP: net.IPv4(127, 0, 0, 1), Mask: net.CIDRMask(32, 32)}}
	if e := h.start(n); e != nil {
		return e
	}
	addr := "tcp:" + strings.Split(h.url, ":")[2]
	addr = strings.TrimSuffix(addr, "/")
	if _, e := adb("", "-s", id, "reverse", "--no-rebind", addr, addr); e != nil {
		h.lan.Close()
		h.lan = nil
		h.png = ""
		h.url = ""
		return e
	}
	h.usbID = id
	h.usbPort = addr
	return nil
}
func (h *hub) usbEnd() {
	if h.usbID == "" {
		return
	}
	id, port := h.usbID, h.usbPort
	h.usbID = ""
	h.usbPort = ""
	s, e := adb("", "-s", id, "reverse", "--list")
	if e == nil && strings.Contains(s, port+" "+port) {
		adb("", "-s", id, "reverse", "--remove", port)
	}
}
