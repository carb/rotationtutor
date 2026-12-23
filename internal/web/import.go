package web

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"time"

	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/tutor"
	"rotationtutor/internal/wcl"
)

type cachedImport struct {
	Key string `json:"key"`
	*wcl.Import
}

func (h *Handler) importReport(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	data, err := h.importer.Import(ctx, string(raw))
	if err != nil {
		writeError(w, err)
		return
	}
	data.Encounter.Compatibility = h.catalog.CompareVersion(data.Encounter.Log)
	entry := cachedImport{rand.Text(), data}
	h.mu.Lock()
	if len(h.imports) == 4 {
		h.imports = h.imports[1:]
	}
	h.imports = append(h.imports, entry)
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, entry)
}

func (h *Handler) analyzeImport(ctx context.Context, part io.Reader, options tutor.Options, export, settings []byte) (tutor.Report, error) {
	key, err := io.ReadAll(io.LimitReader(part, 128))
	if err != nil {
		return tutor.Report{}, err
	}
	h.mu.Lock()
	var data *wcl.Import
	for _, entry := range h.imports {
		if entry.Key == string(key) {
			data = entry.Import
			break
		}
	}
	h.mu.Unlock()
	if data == nil || data.Encounter.Index != options.Encounter {
		return tutor.Report{}, errors.New("import expired. Import the Warcraft Logs URL again.")
	}
	for _, player := range data.Encounter.Players {
		if player.GUID == options.Player {
			pull := combatlog.Pull{Prepull: data.Prepull[player.GUID], FromReport: true, RaidHints: data.RaidHints, Encounter: data.Encounter, Player: player, Events: data.Events, Advanced: true}
			return h.tutor.AnalyzePull(ctx, pull, export, settings, options)
		}
	}
	return tutor.Report{}, errors.New("select a Rogue from this fight")
}
