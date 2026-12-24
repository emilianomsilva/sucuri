package backend

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"sucuri/worker/internal/protocol"
	"sucuri/worker/internal/store"
)

func thumbKind(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".svg":
		return "svg"
	case ".pdf":
		return "pdf"
	case ".mp4", ".mkv", ".avi", ".mov", ".webm", ".m4v", ".wmv", ".mpg", ".mpeg", ".3gp", ".ts", ".m2ts", ".ogv", ".flv":
		return "video"
	case ".jpg", ".jpeg", ".jfif", ".png", ".gif", ".bmp", ".webp", ".tif", ".tiff", ".ico", ".avif", ".heic", ".heif", ".jxl", ".ppm", ".pgm", ".pbm", ".tga", ".jp2", ".dds", ".exr":
		return "raster"
	}
	return "unsupported"
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func imageDims(data []byte) (int64, int64) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return int64(cfg.Width), int64(cfg.Height)
}

func (s *Server) dispatchThumb(method string, p Params) (any, error) {
	switch method {
	case "thumb.kind":
		return map[string]any{"kind": thumbKind(p.Str("path"))}, nil
	case "thumb.freedesktop_name", "thumb.cache_key":
		path := p.Str("path")
		name := md5Hex("file://" + path)
		return map[string]any{"name": name, "key": name}, nil
	case "thumb.cache_get":
		key := filepath.Base(p.Str("key"))
		if key == "" || key == "." || key == "/" {
			return map[string]any{"found": false, "data": nil}, nil
		}
		data, err := os.ReadFile(filepath.Join(s.store.ThumbnailCacheDir(), key))
		if err != nil || len(data) == 0 {
			return map[string]any{"found": false, "data": nil}, nil
		}
		return map[string]any{"found": true, "data": base64.StdEncoding.EncodeToString(data)}, nil
	case "thumb.cache_put":
		key := filepath.Base(p.Str("key"))
		if key == "" || key == "." || key == "/" {
			return map[string]any{"stored": false}, nil
		}
		data, err := base64.StdEncoding.DecodeString(p.Str("data"))
		if err != nil {
			return map[string]any{"stored": false}, nil
		}
		err = store.AtomicWrite(filepath.Join(s.store.ThumbnailCacheDir(), key), data, 0o600)
		return map[string]any{"stored": err == nil}, nil
	case "thumb.cache_total":
		var total int64
		entries, _ := os.ReadDir(s.store.ThumbnailCacheDir())
		for _, e := range entries {
			if fi, err := e.Info(); err == nil && !fi.IsDir() {
				total += fi.Size()
			}
		}
		return map[string]any{"bytes": total}, nil
	case "thumb.cache_evict":
		maxBytes := p.Int("max_bytes", 0)
		if maxBytes <= 0 {
			return map[string]any{"evicted": 0}, nil
		}
		type fileInfo struct {
			path string
			size int64
			mod  time.Time
		}
		dir := s.store.ThumbnailCacheDir()
		entries, _ := os.ReadDir(dir)
		var files []fileInfo
		var total int64
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if fi, err := e.Info(); err == nil {
				files = append(files, fileInfo{filepath.Join(dir, e.Name()), fi.Size(), fi.ModTime()})
				total += fi.Size()
			}
		}
		sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
		evicted := 0
		for _, f := range files {
			if total <= maxBytes {
				break
			}
			if os.Remove(f.path) == nil {
				total -= f.size
				evicted++
			}
		}
		return map[string]any{"evicted": evicted}, nil
	case "thumb.generate":
		return s.generateThumb(p.Str("path"), p.Int("size", 192))
	default:
		return nil, unsupported(method)
	}
}

func (s *Server) generateThumb(path string, size int64) (map[string]any, error) {
	kind := thumbKind(path)
	unsupported := map[string]any{
		"supported": false, "kind": kind, "width": int64(0), "height": int64(0),
		"mime": "", "data": nil,
	}
	if kind == "unsupported" || path == "" {
		return unsupported, nil
	}
	if size <= 0 {
		size = 192
	}
	if size > 1024 {
		size = 1024
	}
	fi, err := os.Stat(path)
	if err != nil {
		return unsupported, nil
	}
	key := md5Hex(fmt.Sprintf("%s|%d|%d", path, size, fi.ModTime().UnixNano()))
	cacheFile := filepath.Join(s.store.ThumbnailCacheDir(), key+".png")
	data, err := os.ReadFile(cacheFile)
	if err != nil || len(data) == 0 {
		data, err = s.renderThumb(path, kind, size, fi)
		if err != nil || len(data) == 0 {
			return unsupported, nil
		}
		_ = os.MkdirAll(filepath.Dir(cacheFile), 0o700)
		_ = store.AtomicWrite(cacheFile, data, 0o600)
	}
	w, h := imageDims(data)
	if w == 0 || h == 0 {
		return unsupported, nil
	}
	return map[string]any{
		"supported": true, "kind": kind, "width": w, "height": h,
		"mime": "image/png", "data": base64.StdEncoding.EncodeToString(data),
	}, nil
}

func (s *Server) renderThumb(path, kind string, size int64, fi os.FileInfo) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "sucuri-thumb-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	switch kind {
	case "pdf":
		return s.renderPDFPage(path, 0, true, size, 0, "")
	case "video":
		if _, err := exec.LookPath("ffmpeg"); err == nil {
			out := filepath.Join(tmpDir, "thumb.png")
			cmd := exec.CommandContext(s.ctx, "ffmpeg", "-y", "-ss", "0.1", "-i", path,
				"-frames:v", "1", "-vf", fmt.Sprintf("scale=%d:-1", size), out)
			prepareCmd(cmd)
			if err := cmd.Run(); err == nil {
				return os.ReadFile(out)
			}
		}
	case "svg":
		if _, err := exec.LookPath("rsvg-convert"); err == nil {
			out := filepath.Join(tmpDir, "thumb.png")
			cmd := exec.CommandContext(s.ctx, "rsvg-convert", "-w", strconv.FormatInt(size, 10), "-o", out, path)
			prepareCmd(cmd)
			if err := cmd.Run(); err == nil {
				return os.ReadFile(out)
			}
		}
		fallthrough
	case "raster":
		// Try ImageMagick, then ffmpeg, then return original for small PNGs.
		for _, tool := range []string{"magick", "convert"} {
			if _, err := exec.LookPath(tool); err == nil {
				out := filepath.Join(tmpDir, "thumb.png")
				args := []string{}
				if tool == "magick" {
					args = append(args, path)
				} else {
					args = append(args, path+"[0]")
				}
				args = append(args, "-thumbnail", fmt.Sprintf("%dx%d", size, size), out)
				cmd := exec.CommandContext(s.ctx, tool, args...)
				prepareCmd(cmd)
				if err := cmd.Run(); err == nil {
					if data, err := os.ReadFile(out); err == nil && len(data) > 0 {
						return data, nil
					}
				}
			}
		}
		if kind == "raster" && fi != nil && fi.Size() < 4*1024*1024 {
			ext := strings.ToLower(filepath.Ext(path))
			if ext == ".png" {
				if data, err := os.ReadFile(path); err == nil {
					return data, nil
				}
			}
		}
		if _, err := exec.LookPath("ffmpeg"); err == nil {
			out := filepath.Join(tmpDir, "thumb.png")
			cmd := exec.CommandContext(s.ctx, "ffmpeg", "-y", "-i", path,
				"-frames:v", "1", "-vf", fmt.Sprintf("scale=%d:-1", size), out)
			prepareCmd(cmd)
			if err := cmd.Run(); err == nil {
				return os.ReadFile(out)
			}
		}
	}
	return nil, fmt.Errorf("thumbnail generation unavailable")
}

// ---------- PDF ----------

func (s *Server) pdfCacheKey(path, extra string) string {
	sum := md5.Sum([]byte(path + "|" + extra))
	return hex.EncodeToString(sum[:])
}

func (s *Server) pdfInfo(p Params) (map[string]any, error) {
	path := p.Str("path")
	if path == "" {
		return nil, invalidf("path is required")
	}
	args := []string{}
	if pw := p.Str("password"); pw != "" {
		args = append(args, "-upw", pw)
	}
	args = append(args, path)
	cmd := exec.CommandContext(s.ctx, toolPath("SUCURI_TOOL_PDFINFO", "pdfinfo"), args...)
	prepareCmd(cmd)
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return nil, errf(protocol.ErrInvalidRequest, "cannot read PDF (missing, corrupt or password-protected)")
	}
	var pages int64
	var width, height float64
	var title, author string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Pages:"):
			pages, _ = strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(line, "Pages:")), 10, 64)
		case strings.HasPrefix(line, "Page size:"):
			rest := strings.TrimSpace(strings.TrimPrefix(line, "Page size:"))
			fields := strings.Fields(rest)
			if len(fields) >= 3 {
				width, _ = strconv.ParseFloat(fields[0], 64)
				height, _ = strconv.ParseFloat(fields[2], 64)
			}
		case strings.HasPrefix(line, "Title:"):
			title = strings.TrimSpace(strings.TrimPrefix(line, "Title:"))
		case strings.HasPrefix(line, "Author:"):
			author = strings.TrimSpace(strings.TrimPrefix(line, "Author:"))
		}
	}
	if pages <= 0 {
		return nil, errf(protocol.ErrInvalidRequest, "cannot read PDF (missing, corrupt or password-protected)")
	}
	return map[string]any{
		"pages": pages, "page_count": pages, "title": title, "author": author,
		"width_pt": width, "height_pt": height,
	}, nil
}

func (s *Server) renderPDFPage(path string, page int64, thumb bool, sizeOrDpi int64, zoom float64, password string) ([]byte, error) {
	if path == "" {
		return nil, invalidf("path is required")
	}
	dpi := int64(108)
	if thumb {
		dpi = sizeOrDpi
		if dpi < 32 {
			dpi = 32
		}
		if dpi > 1600 {
			dpi = 1600
		}
	} else {
		if sizeOrDpi > 0 {
			dpi = sizeOrDpi
		} else {
			if zoom <= 0 {
				zoom = 1.5
			}
			dpi = int64(zoom * 72.0)
			if dpi > 400 {
				dpi = 400
			}
			if dpi < 36 {
				dpi = 36
			}
		}
	}
	extra := fmt.Sprintf("%s|%d|%d", map[bool]string{true: "thumb", false: "page"}[thumb], page, dpi)
	key := s.pdfCacheKey(path, extra)
	dir := filepath.Join(s.store.PreviewCacheDir(), "pdf")
	_ = os.MkdirAll(dir, 0o700)
	cacheFile := filepath.Join(dir, key+".png")
	if data, err := os.ReadFile(cacheFile); err == nil && len(data) > 0 {
		return data, nil
	}
	base := filepath.Join(dir, key)
	tool := toolPath("SUCURI_TOOL_PDFTOPPM", "pdftoppm")
	args := []string{"-png"}
	if password != "" {
		args = append(args, "-upw", password)
	}
	if thumb {
		args = append(args, "-scale-to-x", strconv.FormatInt(dpi, 10), "-scale-to-y", "-1", "-f", "1", "-l", "1", "-singlefile")
	} else {
		args = append(args, "-r", strconv.FormatInt(dpi, 10), "-f", strconv.FormatInt(page+1, 10), "-l", strconv.FormatInt(page+1, 10), "-singlefile")
	}
	args = append(args, path, base)
	cmd := exec.CommandContext(s.ctx, tool, args...)
	prepareCmd(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = out
		return nil, errf(protocol.ErrInvalidRequest, "cannot render PDF page (missing, corrupt, password-protected or page out of range)")
	}
	data, err := os.ReadFile(cacheFile)
	if err != nil || len(data) == 0 {
		return nil, errf(protocol.ErrInvalidRequest, "cannot render PDF page (missing, corrupt, password-protected or page out of range)")
	}
	return data, nil
}

func (s *Server) dispatchPDF(method string, p Params) (any, error) {
	switch method {
	case "pdf.info", "pdf.pages":
		return s.pdfInfo(p)
	case "pdf.render_page", "pdf.render_thumb":
		path := p.Str("path")
		if path == "" {
			return nil, invalidf("path is required")
		}
		thumb := method == "pdf.render_thumb"
		format := p.Str("format")
		if format == "" {
			format = "png"
		}
		if !thumb && format != "png" {
			if format == "rgba" {
				return nil, errf(protocol.ErrInvalidRequest, "rgba render format is not supported by this backend")
			}
			return nil, errf(protocol.ErrInvalidRequest, "unsupported render format")
		}
		var page int64
		var data []byte
		var err error
		if thumb {
			size := p.Int("size", 256)
			data, err = s.renderPDFPage(path, 0, true, size, 0, p.Str("password"))
		} else {
			page = p.Int("page", 0)
			if page < 0 {
				page = 0
			}
			data, err = s.renderPDFPage(path, page, false, p.Int("dpi", 0), p.Float("zoom", 1.5), p.Str("password"))
		}
		if err != nil {
			return nil, err
		}
		w, h := imageDims(data)
		if w*h > 16_000_000 {
			return nil, errf(protocol.ErrInvalidRequest, "rendered page exceeds pixel limit")
		}
		return map[string]any{
			"width": w, "height": h, "format": "png",
			"data": base64.StdEncoding.EncodeToString(data),
		}, nil
	case "pdf.extract_text":
		path := p.Str("path")
		if path == "" {
			return nil, invalidf("path is required")
		}
		tool := toolPath("SUCURI_TOOL_PDFTOTEXT", "pdftotext")
		args := []string{}
		if pw := p.Str("password"); pw != "" {
			args = append(args, "-upw", pw)
		}
		if mp := p.Int("max_pages", 0); mp > 0 {
			args = append(args, "-f", "1", "-l", strconv.FormatInt(mp, 10))
		}
		args = append(args, path, "-")
		cmd := exec.CommandContext(s.ctx, tool, args...)
		prepareCmd(cmd)
		out, err := cmd.Output()
		if err != nil || len(out) == 0 {
			return nil, errf(protocol.ErrInvalidRequest, "cannot extract PDF text (missing, corrupt or password-protected)")
		}
		text := sanitizeUTF8(out)
		maxChars := p.Int("max_chars", 262144)
		if maxChars > 0 && int64(len(text)) > maxChars {
			text = sanitizeUTF8([]byte(text)[:maxChars])
		}
		return map[string]any{"text": text}, nil
	default:
		return nil, unsupported(method)
	}
}

var _ = context.Background
var _ = json.Marshal
