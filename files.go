package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sys/windows"
)

type item struct {
	ID, Name, From, Text, Kind, Time string
	Size                             int64
	Display                          bool
	path                             string
}
type upload struct {
	*item
	offset int64
	last   time.Time
}

func clean(s string) string {
	s = filepath.Base(strings.ReplaceAll(s, "/", "\\"))
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune("<>:\"/\\|?*", r) {
			return '_'
		}
		return r
	}, s)
	s = strings.Trim(s, " .")
	if s == "" {
		s = "未命名文件"
	}
	if len([]rune(s)) > 100 {
		ext := filepath.Ext(s)
		if len([]rune(ext)) > 15 {
			ext = ""
		}
		s = string([]rune(s)[:85]) + ext
	}
	if !filepath.IsLocal(s) {
		s = "_" + s
	}
	return s
}
func (h *hub) find(id string) *item {
	for _, v := range h.items {
		if v.ID == id {
			return v
		}
	}
	return nil
}
func (h *hub) cancel(id string) {
	if u := h.partial[id]; u != nil {
		os.Remove(u.path)
		delete(h.partial, id)
	}
}
func (h *hub) save(u *upload) error {
	// MoveFile fails if the destination exists, including files outside the app.
	src, _ := windows.UTF16PtrFromString(u.path)
	ext := filepath.Ext(u.Name)
	for i := 0; i <= 9999; i++ {
		name := u.Name
		if i > 0 {
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(u.Name, ext), i, ext)
		}
		path := filepath.Join(h.dir, name)
		dst, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		e := windows.MoveFile(src, dst)
		if e == windows.ERROR_FILE_EXISTS || e == windows.ERROR_ALREADY_EXISTS {
			continue
		}
		if e != nil {
			return e
		}
		u.Name = name
		u.path = path
		return nil
	}
	return errors.New("重名文件太多")
}
func (h *hub) files(pc bool, a req, b []byte) (any, []byte, error) {
	who := "mobile"
	if pc {
		who = "pc"
	}
	bad := func(s string) (any, []byte, error) { return nil, nil, errors.New(s) }
	switch a.Op {
	case "init", "text":
		if len(h.items)+len(h.partial) >= 200 || len(h.partial) >= 5 {
			return bad("队列已满，请先移除部分记录")
		}
		v := &item{ID: token(16), From: who, Time: time.Now().Format("15:04"), Kind: "file"}
		if a.Op == "text" {
			if len(a.Text) > 16000 || strings.TrimSpace(a.Text) == "" {
				return bad("请发送 1 至 4000 字")
			}
			v.Text = a.Text
			v.Kind = "text"
			v.Display = pc
			h.items = append(h.items, v)
		} else {
			if a.Size < 0 || a.Size > 64<<30 {
				return bad("单个文件最大 64 GB")
			}
			v.Name = clean(a.Name)
			v.Size = a.Size
			dir := h.dir
			if pc {
				dir = h.stage
			}
			var free uint64
			path, _ := windows.UTF16PtrFromString(dir)
			if windows.GetDiskFreeSpaceEx(path, &free, nil, nil) == nil && int64(free) < v.Size+256<<20 {
				return bad("电脑磁盘空间不足，需额外预留 256 MB")
			}
			v.path = filepath.Join(dir, ".near-"+v.ID+".part")
			f, e := os.OpenFile(v.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				return bad("无法创建临时文件，请检查收件箱权限")
			}
			f.Close()
			if !pc {
				_ = os.WriteFile(v.path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0600)
			}
			switch strings.ToLower(filepath.Ext(v.Name)) {
			case ".jpg", ".jpeg", ".png", ".webp", ".gif":
				v.Display = pc && v.Size <= 25<<20
			}
			h.partial[v.ID] = &upload{v, 0, time.Now()}
		}
		return M{"id": v.ID}, nil, nil
	case "cancel", "put":
		u := h.partial[a.ID]
		if u == nil || u.From != who {
			return bad("传输已过期，请重试")
		}
		if a.Op == "cancel" {
			h.cancel(a.ID)
			return nil, nil, nil
		}
		if a.Offset != u.offset || u.offset+int64(len(b)) > u.Size {
			return bad("文件块顺序错误")
		}
		f, e := os.OpenFile(u.path, os.O_WRONLY|os.O_APPEND, 0)
		if e != nil {
			return bad("无法写入，请检查目录权限")
		}
		_, e = f.Write(b)
		ce := f.Close()
		if e != nil || ce != nil {
			h.cancel(a.ID)
			return bad("写入失败，请检查剩余空间")
		}
		u.offset += int64(len(b))
		u.last = time.Now()
		if u.offset == u.Size {
			if !pc && h.save(u) != nil {
				h.cancel(a.ID)
				return bad("保存失败，请检查文件名或收件箱权限")
			}
			h.items = append(h.items, u.item)
			delete(h.partial, a.ID)
		}
		return M{"offset": u.offset}, nil, nil
	case "get":
		v := h.find(a.ID)
		if v == nil || v.Kind != "file" || !pc && v.From != "pc" || a.Offset < 0 || a.Offset > v.Size {
			return bad("文件不可用")
		}
		f, e := os.Open(v.path)
		if e != nil {
			return bad("文件已经移走")
		}
		defer f.Close()
		buf := make([]byte, min(chunk, v.Size-a.Offset))
		n, e := f.ReadAt(buf, a.Offset)
		if e != nil && e != io.EOF || n != len(buf) {
			return bad("文件已改变，请重新发送")
		}
		return M{"size": v.Size}, buf, nil
	case "remove":
		if pc {
			for i, v := range h.items {
				if v.ID == a.ID {
					if v.From == "pc" && v.path != "" {
						os.Remove(v.path)
					}
					h.items = append(h.items[:i], h.items[i+1:]...)
					if h.show == a.ID {
						h.show = ""
					}
					return nil, nil, nil
				}
			}
		}
	}
	return bad("操作不可用")
}
