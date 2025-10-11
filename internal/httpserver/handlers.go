package httpserver

import (
	"net/http"
	"github.com/dsrtusr88/uplink-go/internal/conf"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	_ = s.tpl.ExecuteTemplate(w, "dashboard", map[string]any{
		"Title": "Uplink",
	})
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	_ = s.tpl.ExecuteTemplate(w, "settings", map[string]any{
		"Title":     "Settings",
		"Cfg":       s.cfg,
		"HasRadarr": s.rad != nil,
		"Saved":     r.URL.Query().Get("saved") == "1",
	})
}

func (s *Server) handleSettingsPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err == nil {
		s.cfg.RadarrURL = r.FormValue("radarr_url")
		s.cfg.RadarrKey = r.FormValue("radarr_apikey")
		_ = conf.Save(conf.DefaultPath, s.cfg)
		s.rebuildRadarr()
	}
	http.Redirect(w, r, "/settings?saved=1", http.StatusSeeOther)
}

func (s *Server) handleMovies(w http.ResponseWriter, r *http.Request) {
	var rows []map[string]any
	var err error
	if s.rad != nil {
		mv, e := s.rad.Movies()
		err = e
		for _, m := range mv {
			rows = append(rows, map[string]any{
				"id": m.Id, "title": m.Title, "year": m.Year, "hasFile": m.HasFile,
				"imdb": m.ImdbId, "tmdb": m.TmdbId,
			})
		}
	}
	_ = s.tpl.ExecuteTemplate(w, "movies", map[string]any{
		"Title":     "Movies",
		"Rows":      rows,
		"Err":       err,
		"HasRadarr": s.rad != nil,
	})
}
