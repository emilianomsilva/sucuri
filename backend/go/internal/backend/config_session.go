package backend

import (
	"encoding/json"
)

func (s *Server) dispatchConfig(method string, p Params) (any, error) {
	switch method {
	case "config.get_settings":
		raw, err := s.store.LoadSettingsRaw(p.Str("config_dir"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"settings": raw}, nil
	case "config.save_settings":
		raw, err := json.Marshal(p["settings"])
		if err != nil {
			return nil, invalidf("invalid settings: %v", err)
		}
		if len(raw) == 0 || string(raw) == "null" {
			raw = []byte(`{}`)
		}
		if err := s.store.SaveSettingsRaw(p.Str("config_dir"), raw); err != nil {
			return nil, err
		}
		return map[string]any{"settings": json.RawMessage(raw)}, nil
	case "config.reset_settings":
		if err := s.store.ResetSettings(p.Str("config_dir")); err != nil {
			return nil, err
		}
		return map[string]any{"settings": map[string]any{}}, nil
	case "config.list_themes":
		themes, err := s.store.ListThemes(p.Str("config_dir"))
		if err != nil {
			return nil, err
		}
		if themes == nil {
			themes = []json.RawMessage{}
		}
		return map[string]any{"themes": themes}, nil
	case "config.import_theme":
		raw, ok := p["theme"]
		if !ok {
			return nil, invalidf("config.import_theme requires theme")
		}
		data, err := json.Marshal(raw)
		if err != nil {
			return nil, invalidf("invalid theme: %v", err)
		}
		theme, err := s.store.ImportTheme(p.Str("config_dir"), json.RawMessage(data))
		if err != nil {
			return nil, invalidf("%v", err)
		}
		return map[string]any{"theme": theme}, nil
	default:
		return nil, unsupported(method)
	}
}

func (s *Server) dispatchSession(method string, p Params) (any, error) {
	switch method {
	case "session.save":
		raw, err := json.Marshal(p["session"])
		if err != nil {
			return nil, invalidf("invalid session: %v", err)
		}
		if len(raw) == 0 || string(raw) == "null" {
			raw = []byte(`{}`)
		}
		if err := s.store.SaveSessionRaw(p.Str("session_dir"), raw); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case "session.load":
		raw, err := s.store.LoadSessionRaw(p.Str("session_dir"))
		if err != nil {
			return nil, err
		}
		if raw == nil {
			return map[string]any{"session": nil}, nil
		}
		return map[string]any{"session": raw}, nil
	default:
		return nil, unsupported(method)
	}
}
