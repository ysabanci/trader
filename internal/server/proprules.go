package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"trader/internal/prop"
	"trader/internal/propwatch"
)

// The ready-made prop programmes, as the administrator tends them: which
// firm's pages no longer say what the panel offers, and the means to say they
// are right or to put them right, without a new version. Reached from the
// Sistem page; every request here is an administrator's or answers 403.

// SetPropWatch attaches the daily reading of the firms' pages.
func (s *Server) SetPropWatch(w *propwatch.Watcher) { s.propWatch = w }

func (s *Server) routePropRules(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/prop-rules", s.adminPropRules)
	mux.HandleFunc("POST /api/admin/prop-rules/check", s.adminPropCheck)
	mux.HandleFunc("POST /api/admin/prop-rules/confirm", s.adminPropConfirm)
	mux.HandleFunc("PUT /api/admin/prop-rules/program", s.adminPropCorrect)
	mux.HandleFunc("DELETE /api/admin/prop-rules/program", s.adminPropRestore)
	mux.HandleFunc("POST /api/admin/prop-rules/mark", s.adminPropMark)
	mux.HandleFunc("DELETE /api/admin/prop-rules/mark", s.adminPropUnmark)
}

// propAdmin lets an administrator through, and answers everybody else.
func (s *Server) propAdmin(w http.ResponseWriter, r *http.Request) bool {
	noStore(w)
	if requireAdmin(w, r) == nil {
		return false
	}
	if s.propWatch == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("prop kurallarını izleme kapalı"))
		return false
	}
	return true
}

func (s *Server) adminPropRules(w http.ResponseWriter, r *http.Request) {
	if s.propAdmin(w, r) {
		s.writePropRules(w)
	}
}

func (s *Server) writePropRules(w http.ResponseWriter) {
	firms, running := s.propWatch.List()
	writeJSON(w, http.StatusOK, map[string]any{"firms": firms, "running": running})
}

// propFirmRequest names a firm; for a check, none means all of them.
type propFirmRequest struct {
	Firm string `json:"firm"`
}

// propReadTimeout is under the proxy's own: a firm has seven pages at most.
const propReadTimeout = 50 * time.Second

func (s *Server) adminPropCheck(w http.ResponseWriter, r *http.Request) {
	var req propFirmRequest
	if !s.propAdmin(w, r) || !readSmall(w, r, &req) {
		return
	}
	if req.Firm == "" {
		s.propWatch.Kick()
		w.WriteHeader(http.StatusAccepted)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), propReadTimeout)
	defer cancel()
	if err := s.propWatch.Check(ctx, req.Firm); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.writePropRules(w)
}

func (s *Server) adminPropConfirm(w http.ResponseWriter, r *http.Request) {
	var req propFirmRequest
	if !s.propAdmin(w, r) || !readSmall(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), propReadTimeout)
	defer cancel()
	if err := s.propWatch.Confirm(ctx, req.Firm); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	log.Printf("prop kuralları: %s onaylandı", req.Firm)
	s.writePropRules(w)
}

func (s *Server) adminPropCorrect(w http.ResponseWriter, r *http.Request) {
	var p prop.Preset
	if !s.propAdmin(w, r) || !readSmall(w, r, &p) {
		return
	}
	if err := s.propWatch.Correct(p); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	log.Printf("prop kuralları: %s %s düzeltildi", p.Firm, p.Program)
	s.writePropRules(w)
}

func (s *Server) adminPropRestore(w http.ResponseWriter, r *http.Request) {
	if !s.propAdmin(w, r) {
		return
	}
	firm, program := r.URL.Query().Get("firm"), r.URL.Query().Get("program")
	if err := s.propWatch.Restore(firm, program); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	log.Printf("prop kuralları: %s %s ilk haline döndü", firm, program)
	s.writePropRules(w)
}

// adminPropMark keeps what the administrator found looking at one thing known of a firm
// by hand. It answers with the mark alone: the list is long, and is gone through line by
// line.
func (s *Server) adminPropMark(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Firm  string `json:"firm"`
		Kind  string `json:"kind"`
		Print string `json:"print"`
		Note  string `json:"note"`
	}
	if !s.propAdmin(w, r) || !readSmall(w, r, &req) {
		return
	}
	mark, err := s.propWatch.Mark(req.Firm, req.Kind, req.Print, req.Note)
	switch {
	case errors.Is(err, propwatch.ErrStale):
		writeErr(w, http.StatusConflict, err)
	case err != nil:
		writeErr(w, http.StatusBadRequest, err)
	default:
		writeJSON(w, http.StatusOK, mark)
	}
}

func (s *Server) adminPropUnmark(w http.ResponseWriter, r *http.Request) {
	if !s.propAdmin(w, r) {
		return
	}
	if err := s.propWatch.Unmark(r.URL.Query().Get("firm"), r.URL.Query().Get("kind")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readSmall decodes a small JSON body, answering 400 when it cannot.
func readSmall(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return false
	}
	return true
}
