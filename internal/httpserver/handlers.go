package httpserver

import "net/http"

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	_ = s.tpl.ExecuteTemplate(w, "dashboard.tmpl", map[string]any{"Title": "Uplink"})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	_ = s.tpl.ExecuteTemplate(w, "settings.tmpl", map[string]any{
		"Title":     "Settings",
		"Cfg":       s.cfg,
		"HasRadarr": s.rad != nil,
	})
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
	_ = s.tpl.ExecuteTemplate(w, "movies.tmpl", map[string]any{
		"Title":     "Movies",
		"Rows":      rows,
		"Err":       err,
		"HasRadarr": s.rad != nil,
	})
}
