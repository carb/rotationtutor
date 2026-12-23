// Package web serves the local browser app and its upload endpoints.
package web

import (
	"bufio"
	"compress/gzip"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/forever"
	"rotationtutor/internal/tutor"
	"rotationtutor/internal/wcl"

	"go.uber.org/fx"
)

//go:embed static/*
var assets embed.FS

const maxBody int64 = 512 << 20
const maxJSON int64 = 2 << 20
const iconCDN = "https://wow.zamimg.com"
const wowsimsCDN = "https://www.wowsims.com"

var iconName = regexp.MustCompile(`^[a-z0-9_-]+$`)

type Config struct {
	Port string
}

type Importer interface {
	Import(context.Context, string) (*wcl.Import, error)
}

type Handler struct {
	importer Importer
	mu       sync.Mutex
	imports  []cachedImport
	log      *combatlog.Reader
	tutor    *tutor.Service
	catalog  *forever.Catalog
}

func NewHandler(reader *combatlog.Reader, service *tutor.Service, catalog *forever.Catalog, importer Importer) *Handler {
	return &Handler{log: reader, tutor: service, catalog: catalog, importer: importer}
}

func (h *Handler) Routes() http.Handler {
	files, _ := fs.Sub(assets, "static")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("GET /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, h.tutor.Profiles())
	})
	mux.HandleFunc("GET /api/artwork/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		kind, id, ok := readEntity(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		icon := strings.ToLower(h.catalog.Icon(kind, id))
		location := "/icons/" + h.catalog.IconFallback(kind, id) + ".jpg"
		if !r.URL.Query().Has("fallback") && iconName.MatchString(icon) {
			localAsset := "icons/" + icon + ".jpg"
			if _, err := fs.Stat(files, localAsset); err == nil {
				location = "/" + localAsset
			} else if h.catalog.HostsIcon(icon) {
				location = wowsimsCDN + "/forever/assets/icons/" + icon + ".jpg"
			} else {
				location = iconCDN + "/images/wow/icons/medium/" + icon + ".jpg"
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.Redirect(w, r, location, http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("GET /api/tooltip/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		kind, id, ok := readEntity(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		tip, ok := h.catalog.Tooltip(kind, id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=86400")
		writeJSON(w, http.StatusOK, tip)
	})
	mux.HandleFunc("POST /api/wcl", h.importReport)
	mux.HandleFunc("POST /api/encounters", h.encounters)
	mux.HandleFunc("POST /api/analyze", h.analyze)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' "+iconCDN+" "+wowsimsCDN+"; frame-ancestors 'none'")
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || (host != "127.0.0.1" && host != "localhost") {
			http.Error(w, "Open the local RotationTutor address.", http.StatusForbidden)
			return
		}
		if r.Method == "POST" {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Scheme != "http" || u.Host != r.Host {
					http.Error(w, "Uploads are accepted from this local app.", http.StatusForbidden)
					return
				}
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "Uploads are accepted from this local app.", http.StatusForbidden)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}
		mux.ServeHTTP(w, r)
	})
}

func readEntity(r *http.Request) (string, int32, bool) {
	kind := r.PathValue("kind")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	return kind, int32(id), err == nil && id > 0 && (kind == "item" || kind == "spell")
}

func Run(lifecycle fx.Lifecycle, config Config, handler *Handler, shutdown fx.Shutdowner) {
	server := &http.Server{
		Addr: net.JoinHostPort("127.0.0.1", config.Port), Handler: handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Minute, IdleTimeout: 45 * time.Second,
	}
	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			listener, err := net.Listen("tcp4", server.Addr)
			if err != nil {
				return err
			}
			log.Printf("RotationTutor is ready at http://%s", listener.Addr())
			go func() {
				if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
					log.Printf("HTTP server: %v", err)
					_ = shutdown.Shutdown(fx.ExitCode(1))
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			defer server.Close()
			return server.Shutdown(ctx)
		},
	})
}

func (h *Handler) encounters(w http.ResponseWriter, r *http.Request) {
	input, err := logStream(w, r.Body)
	if err != nil {
		writeError(w, err)
		return
	}
	defer input.Close()
	pulls, err := h.log.List(r.Context(), input)
	if err != nil {
		writeError(w, err)
		return
	}
	for i := range pulls {
		pulls[i].Compatibility = h.catalog.CompareVersion(pulls[i].Log)
	}
	writeJSON(w, http.StatusOK, pulls)
}

func (h *Handler) analyze(w http.ResponseWriter, r *http.Request) {
	multipart, err := r.MultipartReader()
	if err != nil {
		writeError(w, errors.New("send a multipart form with options, character export, and combat log"))
		return
	}
	var options tutor.Options
	var export, settings []byte
	for {
		part, err := multipart.NextPart()
		if errors.Is(err, io.EOF) {
			writeError(w, errors.New("missing combat log"))
			return
		}
		if err != nil {
			writeError(w, err)
			return
		}
		switch part.FormName() {
		case "options":
			data, err := readField(part)
			if err == nil {
				err = json.Unmarshal(data, &options)
			}
			if err != nil {
				writeError(w, fmt.Errorf("invalid analysis options: %w", err))
				return
			}
		case "export":
			export, err = readField(part)
			if err != nil {
				writeError(w, err)
				return
			}
		case "settings":
			settings, err = readField(part)
			if err != nil {
				writeError(w, err)
				return
			}
		case "log", "import":
			if err := validate(options, export, settings); err != nil {
				writeError(w, err)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
			defer cancel()
			var report tutor.Report
			if part.FormName() == "import" {
				report, err = h.analyzeImport(ctx, part, options, export, settings)
			} else {
				input, readErr := logStream(w, part)
				if readErr != nil {
					writeError(w, readErr)
					return
				}
				defer input.Close()
				report, err = h.tutor.Analyze(ctx, input, export, settings, options)
			}
			if err != nil {
				writeError(w, err)
				return
			}
			for i := range report.Equipment {
				item := &report.Equipment[i]
				item.Quality = h.catalog.ItemQuality(item.ItemID)
			}
			report.Encounter.Compatibility = h.catalog.CompareVersion(report.Encounter.Log)
			writeJSON(w, http.StatusOK, report)
			return
		default:
			writeError(w, errors.New("unexpected field in analysis upload"))
			return
		}
	}
}

func logStream(w http.ResponseWriter, input io.Reader) (io.ReadCloser, error) {
	buffered := bufio.NewReader(input)
	magic, _ := buffered.Peek(2)
	if len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		reader, err := gzip.NewReader(buffered)
		if err != nil {
			return nil, fmt.Errorf("invalid gzip log: %w", err)
		}
		return http.MaxBytesReader(w, reader, maxBody), nil
	}
	return io.NopCloser(buffered), nil
}

func readField(part *multipart.Part) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(part, maxJSON+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxJSON {
		return nil, errors.New("each WoWSims JSON field is limited to 2 MB")
	}
	return data, nil
}

func validate(o tutor.Options, export, settings []byte) error {
	switch {
	case o.Encounter <= 0 || !strings.HasPrefix(o.Player, "Player-"):
		return errors.New("choose an encounter and character")
	case o.Target != "" && !combatlog.IsEnemy(o.Target):
		return errors.New("choose a boss or creature target")
	case len(export) == 0 && len(settings) == 0:
		return errors.New("add an addon export or a full WoWSims JSON export")
	case o.Iterations < 100 || o.Iterations > 5000:
		return errors.New("choose between 100 and 5000 iterations")
	case o.BuffMode != "observed" && o.BuffMode != "raid" && o.BuffMode != "export":
		return errors.New("choose a buff source")
	case o.Slice != "auto" && o.Slice != "on" && o.Slice != "off":
		return errors.New("choose a Slice and Dice policy")
	}
	for _, poison := range []int32{o.MainPoison, o.OffPoison} {
		switch poison {
		case 0, 8928, 8985, 20844:
		default:
			return errors.New("choose a listed poison or keep the WoWSims setting")
		}
	}
	return nil
}

func writeError(w http.ResponseWriter, err error) {
	code := http.StatusUnprocessableEntity
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		code = http.StatusRequestEntityTooLarge
	case errors.Is(err, context.DeadlineExceeded):
		code = http.StatusGatewayTimeout
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}
