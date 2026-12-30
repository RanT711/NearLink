package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type androidState struct {
	sync.Mutex
	cmd     *exec.Cmd
	message string
	busy    bool
}

func (a *androidState) status() M {
	a.Lock()
	defer a.Unlock()
	return M{"running": a.cmd != nil, "message": a.message}
}
func (a *androidState) close() {
	a.Lock()
	defer a.Unlock()
	if a.cmd != nil {
		a.cmd.Process.Kill()
		a.cmd = nil
		a.message = "投屏已停止"
	}
}
func tool(name string, args ...string) *exec.Cmd {
	exe, _ := os.Executable()
	path := filepath.Join(filepath.Dir(exe), "scrcpy-win64-v5.2")
	c := exec.Command(filepath.Join(path, name+".exe"), args...)
	c.Dir = path
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Env = append(os.Environ(), "ADB="+filepath.Join(path, "adb.exe"))
	return c
}
func adb(input string, args ...string) (string, error) {
	c := tool("adb", args...)
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	d := exec.CommandContext(ctx, c.Path, args...)
	d.Dir = c.Dir
	d.SysProcAttr = c.SysProcAttr
	d.Stdin = strings.NewReader(input)
	d.WaitDelay = 500 * time.Millisecond
	b, e := d.CombinedOutput()
	s := strings.TrimSpace(string(b))
	if ctx.Err() != nil {
		return "", errors.New("连接超时，请检查无线调试和端口")
	}
	if e != nil || strings.Contains(s, "failed") || strings.Contains(s, "cannot connect") {
		if s == "" {
			s = "未找到 ADB，请保留完整的 scrcpy 文件夹"
		}
		return "", errors.New(s)
	}
	return s, nil
}
func validAddr(addr string) bool {
	ip, p, e := net.SplitHostPort(addr)
	n, er := strconv.Atoi(p)
	if e != nil || er != nil || n < 1 || n > 65535 || net.ParseIP(ip).To4() == nil {
		return false
	}
	for _, v := range interfaces() {
		if v.subnet.Contains(net.ParseIP(ip)) && ip != v.IP {
			return true
		}
	}
	return false
}
func (a *androidState) run(r req) (any, error) {
	if r.Key == "stop" {
		a.close()
		return M{"message": "已停止投屏。无线调试需在手机上关闭。"}, nil
	}
	a.Lock()
	if a.busy || a.cmd != nil && r.Key != "list" {
		a.Unlock()
		return nil, errors.New("正在连接或投屏，请先停止")
	}
	a.busy = true
	a.Unlock()
	defer func() { a.Lock(); a.busy = false; a.Unlock() }()
	if r.Key == "list" {
		s, e := adb("", "devices", "-l")
		if e != nil {
			return nil, e
		}
		devices := []M{}
		for _, line := range strings.Split(s, "\n") {
			f := strings.Fields(line)
			if len(f) < 2 || f[1] != "device" {
				continue
			}
			name := f[0]
			for _, part := range f[2:] {
				if strings.HasPrefix(part, "model:") {
					name = strings.TrimPrefix(part, "model:") + " · " + f[0]
				}
			}
			devices = append(devices, M{"id": f[0], "name": name})
		}
		return M{"devices": devices}, nil
	}
	if r.Key != "mirror" && !validAddr(r.Addr) {
		return nil, errors.New("请输入同网段的手机 IPv4 地址和端口，例如 192.168.1.8:37001")
	}
	switch r.Key {
	case "pair":
		if !regexp.MustCompile("^[0-9]{6}$").MatchString(r.Code) {
			return nil, errors.New("无线调试配对码应为 6 位数字")
		}
		s, e := adb(r.Code+"\n", "pair", r.Addr)
		if e == nil && !strings.Contains(s, "Successfully paired") {
			return nil, fmt.Errorf("配对未完成 %s", s)
		}
		return M{"message": "配对成功，请填写无线调试主页上的连接地址。"}, e
	case "disconnect":
		s, e := adb("", "disconnect", r.Addr)
		return M{"message": s}, e
	case "connect":
		if _, e := adb("", "connect", r.Addr); e != nil {
			return nil, e
		}
	case "mirror":
		if r.Addr == "" || strings.HasPrefix(r.Addr, "-") || strings.ContainsAny(r.Addr, " \t\r\n") {
			return nil, errors.New("请选择已授权设备")
		}
	default:
		return nil, errors.New("未知操作")
	}
	s, e := adb("", "-s", r.Addr, "get-state")
	if e != nil || !strings.HasSuffix(s, "device") {
		return nil, errors.New("未连接，请检查手机是否授权，并确认使用连接端口")
	}
	c := tool("scrcpy", "--serial="+r.Addr, "--no-audio", "--no-clipboard-autosync", "--max-size=1600", "--window-title=近连 · Android")
	if e = c.Start(); e != nil {
		return nil, errors.New("无法启动 scrcpy，请解压完整安装包")
	}
	a.Lock()
	a.cmd = c
	a.message = "投屏已启动 · " + r.Addr
	a.Unlock()
	go func() {
		e := c.Wait()
		a.Lock()
		defer a.Unlock()
		if a.cmd == c {
			a.cmd = nil
			a.message = "投屏已结束"
			if e != nil {
				a.message = "投屏中断，请检查设备授权和网络连接"
			}
		}
	}()
	return M{"message": "正在打开投屏窗口"}, nil
}
