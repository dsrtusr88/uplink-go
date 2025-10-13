package httpserver

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/analyze"
	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/imdb"
	"github.com/dsrtusr88/uplink-go/internal/mediainfo"
	"github.com/dsrtusr88/uplink-go/internal/omdb"
	"github.com/dsrtusr88/uplink-go/internal/prowlarr"
	"github.com/dsrtusr88/uplink-go/internal/qui"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
	"github.com/dsrtusr88/uplink-go/internal/tmdb"
	"github.com/dsrtusr88/uplink-go/internal/uploadassistant"
)

const (
	// DefaultPort exposes the canonical port the UI binds to when PORT is unset.
	DefaultPort = "8055"

	templateDirEnv  = "TEMPLATE_DIR"
	templatePattern = "*.tmpl"

	radarrStatusCacheTTL   = 30 * time.Second
	prowlarrStatusCacheTTL = 30 * time.Second
	quiStatusCacheTTL      = 30 * time.Second

	uploadAssistantScanTTL = 2 * time.Hour
)

// Server orchestrates routing, templates, configuration and downstream clients.
type Server struct {
	router    *http.ServeMux
	wrapped   http.Handler
	templates *templateStore
	analysis  *analysisCoordinator

	mediaInfoQueue    chan mediaInfoJob
	mediaInfoQueueMu  sync.Mutex
	mediaInfoInFlight map[int]struct{}
	mediaInfoPending  map[int]struct{}

	mu    sync.RWMutex
	cfg   *config.Config
	rad   *radarr.Client
	prowl *prowlarr.Client
	qui   *qui.Client
	meta  *analyze.Service
	mi    *mediainfo.Runner

	syncCtx    context.Context
	syncCancel context.CancelFunc
	syncWG     sync.WaitGroup
	syncMu     sync.RWMutex
	syncPaused bool

	moviesMu           sync.Mutex
	moviesCache        []radarr.Movie
	moviesCacheFetched time.Time
	moviesLastAttempt  time.Time
	moviesCacheErr     error

	mediaInfoCacheMu sync.Mutex
	mediaInfoCache   map[string]mediaInfoCacheEntry

	radarrStatusMu     sync.Mutex
	radarrStatusCached time.Time
	radarrStatusOK     bool
	radarrStatusMsg    string

	prowlarrStatusMu     sync.Mutex
	prowlarrStatusCached time.Time
	prowlarrStatusOK     bool
	prowlarrStatusMsg    string

	quiStatusMu     sync.Mutex
	quiStatusCached time.Time
	quiStatusOK     bool
	quiStatusMsg    string

	uaRunner  *uploadassistant.Runner
	uaScanner *uploadassistant.Scanner
}

// New constructs the HTTP server, loading configuration, templates, and routes.
func New() (*Server, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	templates, err := newTemplateStore()
	if err != nil {
		return nil, err
	}

	syncCtx, cancel := context.WithCancel(context.Background())

	srv := &Server{
		router:            http.NewServeMux(),
		templates:         templates,
		cfg:               cfg,
		analysis:          newAnalysisCoordinator(256, *cfg),
		syncCtx:           syncCtx,
		syncCancel:        cancel,
		mediaInfoCache:    make(map[string]mediaInfoCacheEntry),
		mediaInfoQueue:    make(chan mediaInfoJob, 128),
		mediaInfoInFlight: make(map[int]struct{}),
		uaRunner:          uploadassistant.NewRunner(),
		uaScanner:         uploadassistant.NewScanner(nil, uploadassistant.WithTTL(uploadAssistantScanTTL)),
	}
	if dir := templates.Source(); dir != "" {
		log.Printf("httpserver: using templates from %s", dir)
	}
	srv.registerRoutes()
	srv.rebuildIntegrations()
	srv.analysis.Start(srv)
	srv.startLibrarySync()
	srv.startMediaInfoWorkers()
	srv.wrapped = srv.withMiddlewares(srv.router)

	return srv, nil
}

// Handler exposes the fully wrapped handler chain.
func (s *Server) Handler() http.Handler {
	if s.wrapped != nil {
		return s.wrapped
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
	})
}

// Router returns the bare mux for callers that want to mount custom middleware.
func (s *Server) Router() http.Handler {
	if s.router != nil {
		return s.router
	}
	return http.NewServeMux()
}

// ServeHTTP lets Server satisfy http.Handler directly.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Handler().ServeHTTP(w, r)
}

// ResolvePort returns the port to bind to, preferring PORT and falling back to DefaultPort.
func ResolvePort() string {
	if p := strings.TrimSpace(os.Getenv("PORT")); p != "" {
		return p
	}
	return DefaultPort
}

// ListenAddr returns the address string suitable for net/http servers.
func ListenAddr() string {
	port := ResolvePort()
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}

func (s *Server) registerRoutes() {
	if s.router == nil {
		s.router = http.NewServeMux()
	}

	s.router.Handle("/", methodHandler(http.MethodGet, s.handleDashboard))
	s.router.Handle("/work-status", methodHandler(http.MethodGet, s.handleWorkStatus))
	s.router.Handle("/movies", methodHandler(http.MethodGet, s.handleMovies))
	s.router.Handle("/ua-ready", methodHandler(http.MethodGet, s.handleUploadAssistantReady))
	s.router.Handle("/api/movies/status", methodHandler(http.MethodGet, s.handleMoviesStatus))
	s.router.Handle("/api/movies/stream", methodHandler(http.MethodGet, s.handleMoviesStream))
	s.router.Handle("/api/movies/sync", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			s.handleMoviesSyncTrigger(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	s.router.Handle("/api/movies/sync/pause", methodHandler(http.MethodPost, s.handleMoviesSyncPause))
	s.router.Handle("/api/movies/sync/resume", methodHandler(http.MethodPost, s.handleMoviesSyncResume))
	s.router.Handle("/api/movies/analyze", methodHandler(http.MethodPost, s.handleMovieAnalyzeTMDB))
	s.router.Handle("/api/movies/analyze/tmdb", methodHandler(http.MethodPost, s.handleMovieAnalyzeTMDB))
	s.router.Handle("/api/movies/analyze/mediainfo", methodHandler(http.MethodPost, s.handleMovieMediaInfo))
	s.router.Handle("/api/upload-assistant/ready/scan", methodHandler(http.MethodPost, s.handleUploadAssistantReadyScan))
	s.router.Handle("/api/upload-assistant/jobs", methodHandler(http.MethodPost, s.handleUploadAssistantJobStart))
	s.router.Handle("/api/upload-assistant/jobs/", http.HandlerFunc(s.handleUploadAssistantJobRoutes))
	s.router.Handle("/api/prowlarr/indexers", methodHandler(http.MethodGet, s.handleProwlarrIndexers))
	s.router.Handle("/api/prowlarr/downloadclients", methodHandler(http.MethodGet, s.handleProwlarrDownloadClients))
	s.router.Handle("/api/qui/instances", methodHandler(http.MethodGet, s.handleQuiInstances))
	s.router.Handle("/healthz", methodHandler(http.MethodGet, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	s.router.Handle("/settings", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			s.handleSettingsGet(w, r)
		case http.MethodPost:
			s.handleSettingsPost(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
}

func (s *Server) withMiddlewares(next http.Handler) http.Handler {
	return recoverMiddleware(logMiddleware(mwNoCache(next)))
}

func (s *Server) rebuildIntegrations() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rebuildIntegrationsLocked()
}

func (s *Server) radarrClient() *radarr.Client {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.rad
}

func (s *Server) prowlarrClient() *prowlarr.Client {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.prowl
}

func (s *Server) quiClient() *qui.Client {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.qui
}

func (s *Server) analyzer() *analyze.Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.meta
}

func (s *Server) isLibrarySyncPaused() bool {
	s.syncMu.RLock()
	defer s.syncMu.RUnlock()
	return s.syncPaused
}

func (s *Server) setLibrarySyncPaused(paused bool) bool {
	s.syncMu.Lock()
	changed := s.syncPaused != paused
	s.syncPaused = paused
	s.syncMu.Unlock()
	if changed && s.analysis != nil {
		s.analysis.Notify()
	}
	return changed
}

func (s *Server) configCopy() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cfg == nil {
		return config.Config{}
	}
	return *s.cfg
}

func (s *Server) updateConfig(update func(cfg *config.Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg == nil {
		s.cfg = &config.Config{}
	}
	update(s.cfg)
	if err := s.cfg.Save(); err != nil {
		return err
	}

	s.rebuildIntegrationsLocked()
	return nil
}

func (s *Server) rebuildIntegrationsLocked() {
	s.rad = nil
	s.prowl = nil
	s.qui = nil
	s.meta = nil
	s.mi = nil

	s.radarrStatusMu.Lock()
	s.radarrStatusCached = time.Time{}
	s.radarrStatusOK = false
	s.radarrStatusMsg = ""
	s.radarrStatusMu.Unlock()

	s.prowlarrStatusMu.Lock()
	s.prowlarrStatusCached = time.Time{}
	s.prowlarrStatusOK = false
	s.prowlarrStatusMsg = ""
	s.prowlarrStatusMu.Unlock()

	s.quiStatusMu.Lock()
	s.quiStatusCached = time.Time{}
	s.quiStatusOK = false
	s.quiStatusMsg = ""
	s.quiStatusMu.Unlock()

	s.mediaInfoCacheMu.Lock()
	s.mediaInfoCache = make(map[string]mediaInfoCacheEntry)
	s.mediaInfoCacheMu.Unlock()

	s.mediaInfoQueueMu.Lock()
	s.mediaInfoInFlight = make(map[int]struct{})
	s.mediaInfoQueueMu.Unlock()

	if s.cfg == nil {
		return
	}

	if s.cfg.RadarrURL != "" && s.cfg.RadarrKey != "" {
		client, err := radarr.NewClient(s.cfg.RadarrURL, s.cfg.RadarrKey)
		if err != nil {
			log.Printf("radarr: %v", err)
		} else {
			s.rad = client
		}
	}

	if s.cfg.ProwlarrURL != "" && s.cfg.ProwlarrKey != "" {
		client, err := prowlarr.NewClient(s.cfg.ProwlarrURL, s.cfg.ProwlarrKey)
		if err != nil {
			log.Printf("prowlarr: %v", err)
		} else {
			s.prowl = client
		}
	}

	if s.cfg.QuiURL != "" && s.cfg.QuiKey != "" {
		client, err := qui.NewClient(s.cfg.QuiURL, s.cfg.QuiKey)
		if err != nil {
			log.Printf("qui: %v", err)
		} else {
			s.qui = client
		}
	}

	var tmdbClient *tmdb.Client
	if s.cfg.TMDBKey != "" {
		tmdbClient = tmdb.NewClient(s.cfg.TMDBKey)
		if caPath := strings.TrimSpace(s.cfg.TMDBRootCA); caPath != "" {
			pemData, err := os.ReadFile(caPath)
			if err != nil {
				log.Printf("tmdb root ca %q: %v", caPath, err)
			} else if err := tmdbClient.ConfigureRootCAs(pemData); err != nil {
				log.Printf("tmdb root ca: %v", err)
			}
		}
	}

	var omdbClient *omdb.Client
	if s.cfg.OMDBKey != "" {
		omdbClient = omdb.NewClient(s.cfg.OMDBKey)
	}

	var imdbClient *imdb.Client
	if s.cfg.IMDbKey != "" {
		imdbClient = imdb.NewClient(s.cfg.IMDbKey)
	}

	s.meta = analyze.NewService(tmdbClient, omdbClient, imdbClient)
	if s.analysis != nil && s.cfg != nil {
		s.analysis.UpdateConfig(*s.cfg)
	}

	runner, err := mediainfo.NewRunner(s.cfg.MediaInfoPath)
	if err != nil {
		log.Printf("mediainfo: %v", err)
	} else {
		s.mi = runner
	}

	settings, err := uploadassistant.FromConfig(*s.cfg)
	if err != nil {
		log.Printf("uploadassistant: %v", err)
	} else if s.uaRunner != nil {
		if err := s.uaRunner.Configure(settings); err != nil {
			log.Printf("uploadassistant configure: %v", err)
		}
	}

	trackers := s.cfg.UploadAssistantTrackerCodes()
	if len(trackers) == 0 {
		trackers = []string{"BHD", "ATH"}
	}
	if s.uaScanner == nil {
		s.uaScanner = uploadassistant.NewScanner(trackers, uploadassistant.WithTTL(uploadAssistantScanTTL))
	} else {
		s.uaScanner.UpdateTrackers(trackers)
	}
}

func (s *Server) testRadarr(ctx context.Context, force bool) (bool, string) {
	client := s.radarrClient()
	if client == nil {
		return false, "Radarr is not configured."
	}

	if !force {
		s.radarrStatusMu.Lock()
		cached := !s.radarrStatusCached.IsZero() && time.Since(s.radarrStatusCached) < radarrStatusCacheTTL
		if cached {
			ok := s.radarrStatusOK
			msg := s.radarrStatusMsg
			s.radarrStatusMu.Unlock()
			return ok, msg
		}
		s.radarrStatusMu.Unlock()
	}

	if ctx == nil {
		ctx = context.Background()
	}

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	status, err := client.SystemStatus(reqCtx)
	ok := err == nil
	msg := ""
	if ok {
		msg = "Connected to Radarr " + status.Version
	} else if err != nil {
		msg = err.Error()
	}

	s.radarrStatusMu.Lock()
	s.radarrStatusCached = time.Now()
	s.radarrStatusOK = ok
	s.radarrStatusMsg = msg
	s.radarrStatusMu.Unlock()

	if ok {
		return true, msg
	}
	return false, msg
}

func (s *Server) testProwlarr(ctx context.Context, force bool) (bool, string) {
	client := s.prowlarrClient()
	if client == nil {
		return false, "Prowlarr is not configured."
	}

	if !force {
		s.prowlarrStatusMu.Lock()
		cached := !s.prowlarrStatusCached.IsZero() && time.Since(s.prowlarrStatusCached) < prowlarrStatusCacheTTL
		if cached {
			ok := s.prowlarrStatusOK
			msg := s.prowlarrStatusMsg
			s.prowlarrStatusMu.Unlock()
			return ok, msg
		}
		s.prowlarrStatusMu.Unlock()
	}

	if ctx == nil {
		ctx = context.Background()
	}

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	indexers, err := client.Indexers(reqCtx)
	ok := err == nil
	msg := ""
	if ok {
		msg = fmt.Sprintf("Connected to Prowlarr (%d indexers)", len(indexers))
	} else if err != nil {
		msg = err.Error()
	}

	s.prowlarrStatusMu.Lock()
	s.prowlarrStatusCached = time.Now()
	s.prowlarrStatusOK = ok
	s.prowlarrStatusMsg = msg
	s.prowlarrStatusMu.Unlock()

	if ok {
		return true, msg
	}
	return false, msg
}

func (s *Server) ensureQuiClientKey(ctx context.Context, instance qui.Instance) (string, string) {
	if instance.ID <= 0 {
		return "", "Qui instance is missing an identifier."
	}

	cfg := s.configCopy()
	baseURL := strings.TrimSpace(cfg.QuiURL)
	if cfg.QuiClientKeys != nil {
		if key := strings.TrimSpace(cfg.QuiClientKeys[instance.ID]); key != "" {
			proxyPath := "/proxy/" + key
			proxyURL := qui.ProxyURLWithInstance(baseURL, proxyPath, instance.ID)
			return proxyURL, ""
		}
	}

	client := s.quiClient()
	if client == nil {
		return "", "Qui is not configured."
	}

	if ctx == nil {
		ctx = context.Background()
	}

	name := strings.TrimSpace(cfg.QuiClientName)
	if name == "" {
		name = "Uplink"
	}

	resp, err := client.CreateClientAPIKey(ctx, name, instance.ID)
	if err != nil {
		return "", err.Error()
	}

	key := strings.TrimSpace(resp.Key)
	if key == "" {
		return "", "Qui returned an empty client key."
	}

	proxyPath := strings.TrimSpace(resp.ProxyURL)
	if proxyPath == "" {
		proxyPath = "/proxy/" + key
	}
	proxyURL := qui.ProxyURLWithInstance(baseURL, proxyPath, instance.ID)

	warn := ""
	if err := s.updateConfig(func(cfg *config.Config) {
		if cfg.QuiClientKeys == nil {
			cfg.QuiClientKeys = make(map[int]string)
		}
		cfg.QuiClientKeys[instance.ID] = key
	}); err != nil {
		log.Printf("qui: persist client key: %v", err)
		warn = "Saved a new client key but failed to persist it: " + err.Error()
	}

	return proxyURL, warn
}

func (s *Server) testQui(ctx context.Context, force bool) (bool, string) {
	client := s.quiClient()
	if client == nil {
		return false, "Qui is not configured."
	}

	if !force {
		s.quiStatusMu.Lock()
		cached := !s.quiStatusCached.IsZero() && time.Since(s.quiStatusCached) < quiStatusCacheTTL
		if cached {
			ok := s.quiStatusOK
			msg := s.quiStatusMsg
			s.quiStatusMu.Unlock()
			return ok, msg
		}
		s.quiStatusMu.Unlock()
	}

	if ctx == nil {
		ctx = context.Background()
	}

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	instances, err := client.Instances(reqCtx)
	ok := err == nil
	msg := ""
	if ok {
		msg = fmt.Sprintf("Connected to Qui (%d instance", len(instances))
		if len(instances) != 1 {
			msg += "s"
		}
		msg += ")"
	} else {
		// Try a health check to provide a clearer error when possible.
		if healthErr := client.Health(reqCtx); healthErr != nil {
			msg = healthErr.Error()
		} else if err != nil {
			msg = err.Error()
		}
	}

	s.quiStatusMu.Lock()
	s.quiStatusCached = time.Now()
	s.quiStatusOK = ok
	s.quiStatusMsg = msg
	s.quiStatusMu.Unlock()

	if ok {
		return true, msg
	}
	if msg == "" {
		msg = "Failed to contact Qui."
	}
	return false, msg
}

// mwNoCache disables client-side caching so UI updates are immediately visible.
func mwNoCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, proxy-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		w.Header().Set("Surrogate-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		duration := time.Since(start)
		ip := r.RemoteAddr
		if xfwd := r.Header.Get("X-Forwarded-For"); xfwd != "" {
			ip = xfwd
		}
		log.Printf("%s %s %s %v", ip, r.Method, r.URL.Path, duration)
	})
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func methodHandler(method string, fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		fn(w, r)
	})
}
