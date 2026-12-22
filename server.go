package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/precious-material-issue-return-weight/internal/karigar"
)

// Server is the local web interface and its JSON API over one Store.
type Server struct{ store *Store }

// NewServer builds the handler. Writes from another site open in the same
// browser are refused.
func NewServer(store *Store, ui fs.FS) http.Handler {
	s := &Server{store: store}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(ui))
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("POST /api/entry", s.handleEntry)
	mux.HandleFunc("GET /api/jobs.csv", s.handleJobsCSV)
	mux.HandleFunc("GET /api/statement.csv", s.handleStatementCSV)
	guarded := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		guarded.ServeHTTP(w, r)
	})
}

type state struct {
	Now      string            `json:"now"`
	DataFile string            `json:"dataFile"`
	Karigars []karigar.Entry   `json:"karigars"`
	Jobs     []karigar.JobView `json:"jobs"`
	Accounts []karigar.Account `json:"accounts"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	ledger, now := s.store.Ledger(), time.Now()
	writeJSON(w, http.StatusOK, state{Now: now.Format("2006-01-02T15:04"), DataFile: s.store.Path(),
		Karigars: ledger.Karigars(), Jobs: ledger.Jobs(now), Accounts: ledger.Accounts(now)})
}

func (s *Server) handleEntry(w http.ResponseWriter, r *http.Request) {
	var in karigar.Input
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("could not read the request: %w", err))
		return
	}
	entry, err := s.store.Add(in)
	var confirm karigar.NeedsConfirm
	var disk saveError
	switch {
	case errors.As(err, &confirm):
		// 200, not an error status: the page asks the user and sends it again.
		writeJSON(w, http.StatusOK, map[string]string{"confirm": confirm.Msg})
	case errors.As(err, &disk):
		writeError(w, http.StatusInternalServerError, err)
	case err != nil:
		writeError(w, http.StatusBadRequest, err)
	default:
		writeJSON(w, http.StatusOK, map[string]karigar.Entry{"entry": entry})
	}
}

// ---------- exports ----------

func (s *Server) handleJobsCSV(w http.ResponseWriter, r *http.Request) {
	g := karigar.Grams
	rows := [][]string{{"Job", "Karigar", "Material", "Making", "Weights below are in", "Issued", "Finished back", "Scrap back", "Unused back", "Not back", "Lost %",
		"Wastage agreed %", "Wastage is on", "Wastage allowed", "Short (+) or excess (-)", "Left after settlements", "Standing", "Remarks"}}
	for _, v := range s.store.Ledger().Jobs(time.Now()) {
		// An open job has no result yet: a figure here would read as a verdict.
		allowed, result, left := "open", "open", "open"
		if v.Closed {
			allowed, result, left = g(v.Allowed), g(v.Result), g(v.Unsettled)
		}
		basis := "finished weight"
		if v.Terms.Basis == karigar.OnIssued {
			basis = "issued less unused"
		}
		rows = append(rows, []string{v.Terms.Code, v.Karigar, v.Material, v.Terms.What, v.Unit, g(v.Issued), g(v.Finished), g(v.Scrap), g(v.Unused), g(v.Loss), strings.TrimSuffix(v.Rate, "%"),
			g(v.Terms.Wastage), basis, allowed, result, left, v.Words, strings.Join(v.Notes, "; ")})
	}
	writeCSV(w, "karigar-jobs.csv", rows)
}

func (s *Server) handleStatementCSV(w http.ResponseWriter, r *http.Request) {
	for _, a := range s.store.Ledger().Accounts(time.Now()) {
		if a.Key != r.URL.Query().Get("account") {
			continue
		}
		rows := [][]string{{"Entry", "Version of", "Job", "Happened", "Recorded", "By", "State", "What", "Change, " + a.Unit, "Out with karigar, " + a.Unit, "Reason for change"}}
		for _, line := range a.Lines {
			change, balance := "", ""
			if line.Change != nil {
				change, balance = karigar.Grams(*line.Change), karigar.Grams(*line.Balance)
			}
			e := line.Entry
			rows = append(rows, []string{strconv.Itoa(e.Seq), strconv.Itoa(e.ID), line.Code, e.At, e.RecordedAt, e.By, line.State, line.Text, change, balance, e.Reason})
		}
		writeCSV(w, "karigar-statement.csv", rows)
		return
	}
	writeError(w, http.StatusNotFound, errors.New("there is no such statement"))
}

func writeCSV(w http.ResponseWriter, name string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	fmt.Fprint(w, "\ufeff") // so a spreadsheet reads names in Indian scripts
	for _, row := range rows {
		for i, cell := range row {
			// A typed name such as =HYPERLINK(...) must not run in a spreadsheet.
			if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
				if _, err := strconv.ParseFloat(cell, 64); err != nil {
					row[i] = "'" + cell
				}
			}
		}
	}
	_ = csv.NewWriter(w).WriteAll(rows) // a broken download changes nothing here; the user takes it again
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
