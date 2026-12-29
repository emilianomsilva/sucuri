package main

import (
	"encoding/base64"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	reReColorToken = regexp.MustCompile(`("([^"\\]|\\.)*"|'([^'\\]|\\.)*'|\b(?:fn|def|class|struct|enum|impl|trait|pub|const|let|var|auto|int|void|bool|char|double|float|if|else|elif|for|while|loop|match|switch|case|break|continue|return|import|from|as|use|mod|namespace|public|private|protected|virtual|override|explicit|static|inline|template|typename|true|false|null|nullptr|None|async|await|try|except|catch|throw|new|delete)\b|\b(?:0x[0-9a-fA-F]+|[0-9]+(?:\.[0-9]+)?)\b)`)
	reHexColor     = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)
)

func syntaxMarkup(path, text string, truncated bool) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	hashComment := ext == "py" || ext == "sh" || ext == "bash" || ext == "yaml" || ext == "yml" || ext == "toml"
	dashComment := ext == "sql" || ext == "lua"
	lines := strings.Split(text, "\n")
	if len(lines) > 2000 {
		lines = lines[:2000]
		truncated = true
	}
	var b strings.Builder
	esc := func(v string) string { return strings.ReplaceAll(v, "#", "##") }
	for _, line := range lines {
		code := line
		comment := ""
		if idx := strings.Index(code, "//"); idx >= 0 && !hashComment && !dashComment {
			// Keep URLs/data unchanged only approximately; comments after code.
			comment, code = code[idx:], code[:idx]
		} else if idx := strings.Index(code, "#"); idx >= 0 && hashComment {
			comment, code = code[idx:], code[:idx]
		} else if idx := strings.Index(code, "--"); idx >= 0 && dashComment {
			comment, code = code[idx:], code[:idx]
		}
		pos := 0
		for _, m := range reReColorToken.FindAllStringIndex(code, -1) {
			if m[0] > pos {
				b.WriteString(esc(code[pos:m[0]]))
			}
			tok := code[m[0]:m[1]]
			color := "#89b4fa"
			if strings.HasPrefix(tok, "\"") || strings.HasPrefix(tok, "'") {
				color = "#a6e3a1"
			} else if tok[0] >= '0' && tok[0] <= '9' {
				color = "#f9e2af"
			}
			b.WriteString("#" + color + " ")
			b.WriteString(esc(tok))
			b.WriteString("#")
			pos = m[1]
		}
		if pos < len(code) {
			b.WriteString(esc(code[pos:]))
		}
		if comment != "" {
			b.WriteString("#6c7086 ")
			b.WriteString(esc(comment))
			b.WriteString("#")
		}
		b.WriteString("\n")
	}
	if truncated {
		b.WriteString("#6c7086 … (truncated at 2000 lines)#\n")
	}
	return b.String()
}

func (a *App) requestPreview(path string) {
	if a.bridge == nil || path == "" {
		return
	}
	a.previewPath = path
	a.previewPage = 0
	a.previewImageW, a.previewImageH = 0, 0
	a.previewPDFW, a.previewPDFH = 0, 0
	a.previewPDFAt = time.Time{}
	if o := a.w("pv_status"); o != nil {
		SetLabelText(o, filepath.Base(path)+" — Loading…")
	}
	a.bridge.Request("ui.request_preview", map[string]any{"path": path, "zoom": a.pdfRenderZoom()})
}

func (a *App) clearPreview() {
	a.previewPath = ""
	a.previewPage = 0
	a.previewCount = 0
	a.previewImageW, a.previewImageH = 0, 0
	a.previewPDFW, a.previewPDFH = 0, 0
	a.previewPDFAt = time.Time{}
	a.setText("pv_status", "No file selected")
	SetSubjectInt("preview_mode", 0)
	SetSubjectBool("meta_has_poster", false)
}

func decodeB64(s string) []byte {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	// support data:image/png;base64,...
	if i := strings.Index(s, ","); strings.HasPrefix(s, "data:") && i >= 0 {
		s = s[i+1:]
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		data, _ = base64.RawStdEncoding.DecodeString(s)
	}
	return data
}

func (a *App) showPreviewImage(path, title, data string) {
	pngData := decodeB64(data)
	if len(pngData) == 0 {
		a.showPreviewMeta(path, title, "Image preview unavailable.")
		return
	}
	w, h := pngDimensions(pngData)
	if w <= 0 || h <= 0 {
		a.showPreviewMeta(path, title, "Image preview unavailable.")
		return
	}
	a.previewImageW, a.previewImageH = w, h
	if img := a.w("pv_image"); img != nil {
		SetImageDsc(img, NewImagePng(pngData))
	}
	SetSubjectInt("preview_mode", 1)
	if title == "" {
		title = filepath.Base(path)
	}
	a.setText("pv_status", title)
	a.previewPDFAt = time.Time{}
	a.applyPreviewZoom()
}

func (a *App) showPreviewText(path, title, text string, truncated bool) {
	if l := a.w("pv_text_label"); l != nil {
		SetLabelText(l, syntaxMarkup(path, text, truncated))
	}
	SetSubjectInt("preview_mode", 3)
	if title == "" {
		title = filepath.Base(path)
	}
	a.setText("pv_status", title)
	a.previewPDFAt = time.Time{}
	a.applyPreviewZoom()
}

func (a *App) showPreviewMarkdown(path, title, text string) {
	if l := a.w("pv_md_label"); l != nil {
		SetLabelText(l, syntaxMarkup(path, text, false))
	}
	SetSubjectInt("preview_mode", 4)
	if title == "" {
		title = filepath.Base(path)
	}
	a.setText("pv_status", title)
	a.previewPDFAt = time.Time{}
	a.applyPreviewZoom()
}

func (a *App) showPreviewMeta(path, title, text string) {
	if l := a.w("pv_meta_label"); l != nil {
		SetLabelText(l, text)
	}
	SetSubjectBool("meta_has_poster", false)
	SetSubjectInt("preview_mode", 5)
	if title == "" {
		title = filepath.Base(path)
	}
	a.setText("pv_status", title)
	a.previewPDFAt = time.Time{}
	a.applyPreviewZoom()
}

func (a *App) showPreviewPDF(path, title string, page, pageCount int, pngBase64, text string) {
	a.previewPath = path
	a.previewPage = page
	a.previewCount = pageCount
	a.previewPDFAt = time.Time{}
	if pngData := decodeB64(pngBase64); len(pngData) > 0 {
		if w, h := pngDimensions(pngData); w > 0 && h > 0 {
			a.previewPDFW, a.previewPDFH = w, h
		}
		if img := a.w("pv_pdf_image"); img != nil {
			SetImageDsc(img, NewImagePng(pngData))
		}
	}
	if p := a.w("pv_pdf_page"); p != nil {
		SetLabelText(p, fmt.Sprintf("Page %d / %d", page+1, maxInt(1, pageCount)))
	}
	if l := a.w("pv_pdf_text_label"); l != nil {
		SetLabelText(l, text)
	}
	SetSubjectInt("pdf_show_text", boolToInt(IsChecked(a.w("pv_pdf_text_check"))))
	SetSubjectInt("preview_mode", 2)
	if title == "" {
		title = filepath.Base(path)
	}
	a.setText("pv_status", title)
	a.applyPreviewZoom()
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func hexColor(raw string) string {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if reHexColor.MatchString(raw) {
		return strings.ToLower(raw)
	}
	return "cdd6f4"
}

var ansi16 = []string{
	"000000", "cc0000", "00cc00", "cccc00", "0000cc", "cc00cc", "00cccc", "cccccc",
	"666666", "ff0000", "00ff00", "ffff00", "0000ff", "ff00ff", "00ffff", "ffffff",
}

func ansi256(n int) string {
	if n < 0 {
		return ""
	}
	if n < 16 {
		return ansi16[n]
	}
	if n < 232 {
		n -= 16
		steps := []int{0, 95, 135, 175, 215, 255}
		r := steps[(n/36)%6]
		g := steps[(n/6)%6]
		b := steps[n%6]
		return fmt.Sprintf("%02x%02x%02x", r, g, b)
	}
	g := 8 + (n-232)*10
	if g > 255 {
		g = 255
	}
	return fmt.Sprintf("%02x%02x%02x", g, g, g)
}

func (a *App) appendPTY(chunk string) {
	if chunk == "" {
		return
	}
	// Strip carriage returns used by progress/spinner output.
	a.terminalRaw += chunk
	if len(a.terminalRaw) > 40000 {
		a.terminalRaw = a.terminalRaw[len(a.terminalRaw)-40000:]
	}
	a.terminalMarkup = ansiToMarkup(a.terminalRaw)
	a.renderTerminal()
}

func ansiToMarkup(raw string) string {
	var out strings.Builder
	color := ""
	var seg strings.Builder
	flush := func() {
		if seg.Len() == 0 {
			return
		}
		text := strings.ReplaceAll(seg.String(), "#", "##")
		if color != "" {
			out.WriteString("#" + color + " ")
			out.WriteString(text)
			out.WriteString("#")
		} else {
			out.WriteString(text)
		}
		seg.Reset()
	}
	clamp255 := func(n int) int {
		if n < 0 {
			return 0
		}
		if n > 255 {
			return 255
		}
		return n
	}
	applySGR := func(params []string) {
		flush()
		if len(params) == 0 {
			params = []string{"0"}
		}
		for i := 0; i < len(params); i++ {
			n, _ := strconv.Atoi(params[i])
			switch {
			case params[i] == "" || n == 0:
				color = ""
			case n >= 30 && n <= 37:
				color = ansi16[n-30]
			case n >= 90 && n <= 97:
				color = ansi16[8+(n-90)]
			case n == 39:
				color = ""
			case (n == 38 || n == 48) && i+2 < len(params):
				mode, _ := strconv.Atoi(params[i+1])
				if mode == 5 {
					n2, _ := strconv.Atoi(params[i+2])
					if n == 38 {
						color = ansi256(n2)
					}
					i += 2
				} else if mode == 2 && i+4 < len(params) {
					r, _ := strconv.Atoi(params[i+2])
					g, _ := strconv.Atoi(params[i+3])
					b, _ := strconv.Atoi(params[i+4])
					if n == 38 {
						color = fmt.Sprintf("%02x%02x%02x", clamp255(r), clamp255(g), clamp255(b))
					}
					i += 4
				}
			}
		}
	}
	for i := 0; i < len(raw); {
		ch := raw[i]
		if ch == 0x1b {
			if i+1 < len(raw) && (raw[i+1] == '[' || raw[i+1] == ']') {
				kind := raw[i+1]
				if kind == ']' {
					// OSC: skip until BEL or ST
					j := i + 2
					for j < len(raw) && raw[j] != 0x07 && !(raw[j] == 0x1b && j+1 < len(raw) && raw[j+1] == '\\') {
						j++
					}
					if j+1 < len(raw) && raw[j] == 0x1b {
						j += 2
					} else if j < len(raw) {
						j++
					}
					i = j
					continue
				}
				j := i + 2
				for j < len(raw) && !(raw[j] >= 0x40 && raw[j] <= 0x7e) {
					j++
				}
				if j >= len(raw) {
					break
				}
				final := raw[j]
				body := raw[i+2 : j]
				if final == 'm' {
					if body == "" {
						applySGR(nil)
					} else {
						applySGR(strings.Split(body, ";"))
					}
				} else if final == 'J' && (body == "2" || body == "3") {
					flush()
					out.Reset()
				}
				i = j + 1
				continue
			}
			i++
			if i < len(raw) {
				i++
			}
			continue
		}
		switch ch {
		case '\r':
			// ignore CR
			i++
		case '\b':
			flush()
			s := out.String()
			if len(s) > 0 {
				out.Reset()
				out.WriteString(s[:len(s)-1])
			}
			i++
		case '\t':
			seg.WriteString("    ")
			i++
		default:
			seg.WriteByte(ch)
			i++
		}
	}
	flush()
	return out.String()
}

func (a *App) showPreviewPoster(data string) {
	pngData := decodeB64(data)
	if len(pngData) == 0 {
		SetSubjectBool("meta_has_poster", false)
		return
	}
	if img := a.w("pv_meta_poster_img"); img != nil {
		SetImageDsc(img, NewImagePng(pngData))
		SetSubjectBool("meta_has_poster", true)
		a.applyPreviewMetaZoom()
	}
}
