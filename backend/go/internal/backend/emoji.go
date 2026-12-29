package backend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type emojiEntry struct {
	Glyph    string
	Name     string
	Keywords string
	Category string
}

type emojiFile struct {
	Categories []struct {
		ID     string `json:"id"`
		Label  string `json:"label"`
		Emojis []struct {
			E string `json:"e"`
			N string `json:"n"`
			K string `json:"k"`
		} `json:"emojis"`
	} `json:"categories"`
}

var (
	emojiOnce    sync.Once
	emojiLoaded  []emojiEntry
	emojiCatList []string
)

func emojiAssetCandidates() []string {
	var out []string
	if dir := os.Getenv("SUCURI_ASSETS_DIR"); dir != "" {
		out = append(out, filepath.Join(dir, "emojis.json"))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		out = append(out,
			filepath.Join(exeDir, "assets", "emojis.json"),
			filepath.Join(exeDir, "..", "assets", "emojis.json"),
			filepath.Join(exeDir, "..", "..", "assets", "emojis.json"),
		)
	}
	out = append(out, "assets/emojis.json", "../assets/emojis.json", "../../assets/emojis.json")
	return out
}

func loadEmojiData() {
	emojiOnce.Do(func() {
		for _, p := range emojiAssetCandidates() {
			data, err := os.ReadFile(p)
			if err != nil || len(data) == 0 {
				continue
			}
			var doc emojiFile
			if json.Unmarshal(data, &doc) != nil {
				continue
			}
			for _, cat := range doc.Categories {
				if cat.ID == "" {
					continue
				}
				emojiCatList = append(emojiCatList, cat.ID)
				for _, e := range cat.Emojis {
					if e.E == "" {
						continue
					}
					emojiLoaded = append(emojiLoaded, emojiEntry{
						Glyph: e.E, Name: e.N, Keywords: e.K, Category: cat.ID,
					})
				}
			}
			if len(emojiLoaded) > 0 {
				return
			}
		}
		// Small embedded fallback so search works even if assets are missing.
		emojiLoaded = []emojiEntry{
			{Glyph: "😀", Name: "grinning face", Category: "smileys"},
			{Glyph: "😃", Name: "grinning face with big eyes", Category: "smileys"},
			{Glyph: "🔥", Name: "fire", Category: "nature"},
			{Glyph: "⭐", Name: "star", Category: "symbols"},
			{Glyph: "📁", Name: "file folder", Category: "objects"},
		}
		emojiCatList = []string{"smileys", "nature", "symbols", "objects"}
	})
}

func emojiScore(e emojiEntry, raw, q string) int {
	name := strings.ToLower(e.Name)
	kw := strings.ToLower(e.Keywords)
	glyph := e.Glyph
	if glyph == raw || strings.EqualFold(glyph, raw) {
		return 100
	}
	if name == q {
		return 90
	}
	if strings.HasPrefix(name, q) {
		return 85
	}
	if strings.Contains(name, q) {
		return 75
	}
	if strings.Contains(kw, q) {
		return 60
	}
	// subsequence match, e.g. "smil" matches "smiling face"
	qi := 0
	for i := 0; i < len(name) && qi < len(q); i++ {
		if name[i] == q[qi] {
			qi++
		}
	}
	if qi == len(q) {
		return 30
	}
	return 0
}

func searchEmojis(query, category string, limit int64) map[string]any {
	loadEmojiData()
	if limit <= 0 {
		limit = 240
	}
	if limit > 2000 {
		limit = 2000
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var results []map[string]any
	total := 0
	if q == "" {
		target := category
		if target == "" && len(emojiCatList) > 0 {
			target = emojiCatList[0]
		}
		for _, e := range emojiLoaded {
			if target != "" && e.Category != target {
				continue
			}
			total++
			if int64(len(results)) < limit {
				results = append(results, map[string]any{"glyph": e.Glyph, "name": e.Name, "category": e.Category})
			}
		}
	} else {
		type scored struct {
			e emojiEntry
			s int
		}
		var matches []scored
		for _, e := range emojiLoaded {
			if category != "" && e.Category != category {
				continue
			}
			if s := emojiScore(e, strings.TrimSpace(query), q); s > 0 {
				matches = append(matches, scored{e: e, s: s})
			}
		}
		total = len(matches)
		sort.SliceStable(matches, func(i, j int) bool {
			if matches[i].s != matches[j].s {
				return matches[i].s > matches[j].s
			}
			if matches[i].e.Category != matches[j].e.Category {
				return matches[i].e.Category < matches[j].e.Category
			}
			return matches[i].e.Name < matches[j].e.Name
		})
		for _, m := range matches {
			if int64(len(results)) >= limit {
				break
			}
			results = append(results, map[string]any{
				"glyph": m.e.Glyph, "name": m.e.Name, "category": m.e.Category,
			})
		}
	}
	if results == nil {
		results = []map[string]any{}
	}
	return map[string]any{"emojis": results, "total": total}
}
