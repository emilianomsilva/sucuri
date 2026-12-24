package bridge

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func sessionExt(path string) string {
	base := strings.ToLower(filepath.Base(path))
	if dot := strings.LastIndexByte(base, '.'); dot >= 0 && dot+1 < len(base) {
		return base[dot+1:]
	}
	return ""
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var (
	imgExts     = []string{"png", "jpg", "jpeg", "jfif", "gif", "webp", "bmp", "ico", "svg", "avif", "tif", "tiff", "heic", "heif", "jxl", "ppm", "pgm", "pbm", "tga", "jp2", "dds", "exr"}
	mdExts      = []string{"md", "markdown"}
	officeExts  = []string{"docx", "docm", "odt", "odg", "pptx", "pptm", "odp", "ods", "xlsx", "xlsm"}
	archiveExts = []string{"zip", "tar", "tgz", "gz", "xz", "bz2", "tbz2", "txz", "7z", "rar", "jar", "war", "apk", "epub", "cbz", "zst"}
	videoExts   = []string{"mp4", "mkv", "avi", "mov", "webm", "m4v", "wmv", "mpg", "mpeg", "3gp", "ts", "m2ts", "ogv", "flv"}
	audioExts   = []string{"mp3", "wav", "flac", "ogg", "oga", "m4a", "aac", "opus", "aif", "aiff", "wma", "ape"}
	binaryExts  = []string{"exe", "dll", "so", "dylib", "bin", "deb", "rpm", "iso", "img", "dmg", "class", "o", "a", "obj", "lib", "pyc", "woff", "woff2", "ttf", "otf"}
)

func (s *Server) nextPreviewToken() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.previewSeq++
	return s.previewSeq
}

func (s *Server) previewStale(token int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return token != s.previewSeq
}

func looksBinaryText(text string) bool {
	for _, r := range text {
		if r == 0 {
			return true
		}
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			return true
		}
	}
	return false
}

func formatFullTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func mediaMetaText(media map[string]any, path string, fi os.FileInfo) string {
	lines := []string{}
	kind := strValue(media, "kind")
	if kind == "" || kind == "other" {
		kind = "media"
	}
	lines = append(lines, "Type: "+kind)
	w := intValue(media, 0, "width")
	h := intValue(media, 0, "height")
	if w > 0 && h > 0 {
		lines = append(lines, "Dimensions: "+formatInt(w)+" × "+formatInt(h))
	}
	dur := intValue(media, 0, "duration_ms")
	if dur > 0 {
		lines = append(lines, "Duration: "+formatDuration(dur))
	}
	br := intValue(media, 0, "bitrate")
	if br > 0 {
		lines = append(lines, "Bitrate: "+formatBitrate(br))
	}
	for _, kv := range [][2]string{{"codec", "Codec"}, {"title", "Title"}, {"artist", "Artist"}, {"album", "Album"}} {
		if v := strValue(media, kv[0]); v != "" {
			lines = append(lines, kv[1]+": "+v)
		}
	}
	if fi != nil {
		lines = append(lines, "Size: "+formatInt(fi.Size())+" bytes")
		if !fi.ModTime().IsZero() {
			lines = append(lines, "Modified: "+formatFullTime(fi.ModTime()))
		}
	}
	lines = append(lines, "Path: "+path)
	return strings.Join(lines, "\n")
}

func formatInt(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [24]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func formatDuration(ms int64) string {
	totalS := ms / 1000
	h := totalS / 3600
	m := (totalS % 3600) / 60
	s := totalS % 60
	pad := func(x int64) string {
		if x < 10 {
			return "0" + formatInt(x)
		}
		return formatInt(x)
	}
	if h > 0 {
		return formatInt(h) + ":" + pad(m) + ":" + pad(s)
	}
	return formatInt(m) + ":" + pad(s)
}

func formatBitrate(bps int64) string {
	if bps >= 1000000 {
		milli := (bps*100 + 500000) / 1000000
		return formatInt(milli/100) + "." + pad2(milli%100) + " Mbps"
	}
	return formatInt((bps+500)/1000) + " kbps"
}

func pad2(v int64) string {
	if v < 10 {
		return "0" + formatInt(v)
	}
	return formatInt(v)
}

// encodeImageFileAsPNG decodes standard-library supported image formats
// (PNG/JPEG/GIF) and re-encodes them as PNG. The LVGL frontend embeds a PNG
// decoder only, so every image preview event must carry PNG bytes.
func encodeImageFileAsPNG(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Server) requestPreview(path string, zoom float64) {
	if zoom <= 0 {
		zoom = 1.0
	}
	token := s.nextPreviewToken()
	fi, err := os.Stat(path)
	if err != nil {
		s.emit(EventPreviewMeta, map[string]any{
			"path": path, "title": filepath.Base(path),
			"text": "Preview unavailable for this file.\nPath: " + path,
		})
		return
	}
	ext := sessionExt(path)
	title := filepath.Base(path)

	showMeta := func(text string) {
		if s.previewStale(token) {
			return
		}
		s.emit(EventPreviewMeta, map[string]any{"path": path, "title": title, "text": text})
	}
	genericMeta := func(note string) {
		text := note
		if fi.IsDir() {
			text += "\nDirectory: " + path
		} else {
			text += "\nPath: " + path
			text += "\nSize: " + formatInt(fi.Size()) + " bytes"
			if !fi.ModTime().IsZero() {
				text += "\nModified: " + formatFullTime(fi.ModTime())
			}
		}
		showMeta(text)
	}

	if containsStr(imgExts, ext) {
		if ext == "png" && fi.Size() <= 16*1024*1024 {
			if data, err := os.ReadFile(path); err == nil {
				if s.previewStale(token) {
					return
				}
				s.emit(EventPreviewImage, map[string]any{
					"path": path, "title": title,
					"data": base64.StdEncoding.EncodeToString(data),
				})
				return
			}
		}
		if fi.Size() <= 32*1024*1024 {
			if pngBytes, err := encodeImageFileAsPNG(path); err == nil && len(pngBytes) > 0 {
				if s.previewStale(token) {
					return
				}
				s.emit(EventPreviewImage, map[string]any{
					"path": path, "title": title,
					"data": base64.StdEncoding.EncodeToString(pngBytes),
				})
				return
			}
		}
		res, err := s.call("thumb", "thumb.generate", map[string]any{"path": path, "size": 1024})
		if s.previewStale(token) {
			return
		}
		if err == nil && strValue(res, "data") != "" && boolValue(res, false, "supported") {
			s.emit(EventPreviewImage, map[string]any{
				"path": path, "title": title, "data": strValue(res, "data"),
			})
			return
		}
		showMeta("Image preview unavailable for this file.\nPath: " + path)
		return
	}

	if fi.IsDir() {
		res, _ := s.call("fs", "fs.stat", map[string]any{"path": path})
		if s.previewStale(token) {
			return
		}
		meta := "Directory: " + path + "\nMode: " + strValue(res, "mode")
		showMeta(meta)
		return
	}

	if ext == "pdf" {
		s.requestPDFPage(path, 0, zoom, token)
		return
	}

	if containsStr(videoExts, ext) || containsStr(audioExts, ext) {
		mediaRes, mediaErr := s.call("fs", "fs.probe_media", map[string]any{"path": path})
		var poster string
		if containsStr(videoExts, ext) {
			if tres, err := s.call("thumb", "thumb.generate", map[string]any{"path": path, "size": 640}); err == nil && boolValue(tres, false, "supported") {
				poster = strValue(tres, "data")
			}
		}
		if s.previewStale(token) {
			return
		}
		var text string
		if mediaErr == nil {
			text = mediaMetaText(mediaRes, path, fi)
		} else {
			text = "Media preview unavailable for this file.\nSize: " + formatInt(fi.Size()) + " bytes\nPath: " + path
		}
		params := map[string]any{"path": path, "title": title, "text": text}
		if poster != "" {
			params["poster_b64"] = poster
		}
		s.emit(EventPreviewMeta, params)
		return
	}

	if containsStr(archiveExts, ext) || strings.HasSuffix(strings.ToLower(path), ".tar.gz") ||
		strings.HasSuffix(strings.ToLower(path), ".tar.xz") || strings.HasSuffix(strings.ToLower(path), ".tar.bz2") {
		res, err := s.call("archive", "archive.list", map[string]any{"path": path})
		if s.previewStale(token) {
			return
		}
		if err != nil {
			genericMeta("Archive preview unavailable.")
			return
		}
		var b strings.Builder
		b.WriteString("Archive contents:\n")
		shown := 0
		for _, v := range asSlice(res["entries"]) {
			if shown >= 100 {
				b.WriteString("…\n")
				break
			}
			if e, ok := v.(map[string]any); ok {
				b.WriteString(strValue(e, "name"))
				if sz := intValue(e, 0, "size"); sz > 0 {
					b.WriteString(" (" + formatInt(sz) + " bytes)")
				}
				b.WriteByte('\n')
				shown++
			}
		}
		if shown == 0 {
			b.WriteString("(empty archive)\n")
		}
		b.WriteString("\nPath: " + path)
		showMeta(b.String())
		return
	}

	if containsStr(binaryExts, ext) {
		genericMeta("Binary file — no preview available.")
		return
	}

	if containsStr(officeExts, ext) {
		res, err := s.call("fs", "fs.extract_text", map[string]any{"path": path, "maxBytes": 262144})
		if s.previewStale(token) {
			return
		}
		text := strValue(res, "text")
		if err != nil || strings.TrimSpace(text) == "" || strings.HasPrefix(text, "PK\x03\x04") {
			genericMeta("Document preview unavailable for this file.")
			return
		}
		s.emit(EventPreviewText, map[string]any{
			"path": path, "title": title, "text": text, "truncated": boolValue(res, false, "truncated"),
		})
		return
	}

	res, err := s.call("fs", "fs.read_text", map[string]any{"path": path, "maxBytes": 262144})
	if s.previewStale(token) {
		return
	}
	if err != nil {
		genericMeta("Preview unavailable for this file.")
		return
	}
	text := strValue(res, "text")
	if looksBinaryText(text) {
		genericMeta("Binary file — no preview available.")
		return
	}
	if containsStr(mdExts, ext) {
		s.emit(EventPreviewMarkdown, map[string]any{"path": path, "title": title, "text": text})
		return
	}
	s.emit(EventPreviewText, map[string]any{
		"path": path, "title": title, "text": text, "truncated": boolValue(res, false, "truncated"),
	})
}

func (s *Server) requestPDFPage(path string, page int, zoom float64, token int64) {
	title := filepath.Base(path)
	fail := func(note string) {
		if s.previewStale(token) {
			return
		}
		s.emit(EventPreviewMeta, map[string]any{
			"path": path, "title": title, "text": note + "\nPath: " + path,
		})
	}
	if zoom < 0.25 {
		zoom = 0.25
	}
	if zoom > 5.0 {
		zoom = 5.0
	}
	info, err := s.call("pdf", "pdf.info", map[string]any{"path": path})
	if s.previewStale(token) {
		return
	}
	if err != nil {
		fail("PDF preview unavailable for this file.")
		return
	}
	pages := intValue(info, 0, "pages")
	if pages <= 0 {
		pages = intValue(info, 0, "page_count")
	}
	if pages <= 0 {
		fail("PDF preview unavailable for this file.")
		return
	}
	safePage := int64(page)
	if safePage < 0 {
		safePage = 0
	}
	if safePage >= pages {
		safePage = pages - 1
	}
	rendered, err := s.call("pdf", "pdf.render_page", map[string]any{
		"path": path, "page": safePage, "zoom": zoom, "format": "png",
	})
	if s.previewStale(token) {
		return
	}
	if err != nil {
		fail("PDF page unavailable for this file.")
		return
	}
	png := strValue(rendered, "data")
	if png == "" {
		png = strValue(rendered, "bytes")
	}
	if png == "" {
		fail("PDF page unavailable for this file.")
		return
	}
	textRes, _ := s.call("pdf", "pdf.extract_text", map[string]any{
		"path": path, "max_pages": safePage + 1, "max_chars": 65536,
	})
	if s.previewStale(token) {
		return
	}
	s.emit(EventPreviewPDF, map[string]any{
		"path": path, "title": title, "page": safePage, "page_count": pages,
		"png_base64": png, "text": strValue(textRes, "text"),
	})
}
