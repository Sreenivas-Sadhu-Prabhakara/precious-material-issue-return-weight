package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func open(t *testing.T, path string) http.Handler {
	t.Helper()
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, ui)
}

func call(h http.Handler, method, path, body string, headers ...string) (int, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

const (
	person = `{"kind":"karigar","by":"Asha","at":"2026-01-05T08:00","fields":{"name":"=HYPERLINK(\"x\")"}}`
	job    = `{"kind":"job","by":"Asha","at":"2026-01-05T08:00","fields":{"karigar":"1","code":"J-1","what":"rings","material":"gold","wastage":"0","basis":"finished","step":"10"}}`
	issue  = `{"kind":"issue","job":2,"by":"Asha","at":"2026-01-06T10:00","fields":{"gross":"50","other":"0","purity":"916","tested":"tested"}}`
	back   = `{"kind":"return","job":2,"by":"Asha","at":"2026-01-07T10:00","fields":{"part":"finished","gross":"49","other":"0","purity":"916","tested":"tested"}}`
	closed = `{"kind":"close","job":2,"by":"Asha","at":"2026-01-08T10:00"%s}`
)

func TestEntriesSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	h := open(t, path)
	for _, body := range []string{person, job, issue, back} {
		if code, answer := call(h, "POST", "/api/entry", body); code != 200 || !strings.Contains(answer, `"entry"`) {
			t.Fatal(code, answer)
		}
	}
	if _, body := call(h, "GET", "/api/jobs.csv", ""); !strings.Contains(body, ",open,open,open,") {
		t.Fatalf("an open job shows a verdict: %s", body)
	}
	if code, body := call(h, "POST", "/api/entry", fmt.Sprintf(closed, "")); code != 200 || !strings.Contains(body, "0.916 g fine short") || strings.Contains(body, `"entry"`) {
		t.Fatalf("closing short was not questioned: %d %s", code, body)
	}
	if code, body := call(h, "POST", "/api/entry", fmt.Sprintf(closed, `,"confirm":true`)); code != 200 || !strings.Contains(body, `"entry"`) {
		t.Fatal(code, body)
	}
	if code, body := call(h, "POST", "/api/entry", strings.Replace(issue, `"916"`, `"22"`, 1)); code != 400 {
		t.Fatal(code, body)
	}

	h = open(t, path)
	_, body := call(h, "GET", "/api/state", "")
	var s struct {
		Accounts []struct {
			Key        string
			Out, Short int64
		}
	}
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Accounts) != 1 || s.Accounts[0].Out != 916 || s.Accounts[0].Short != 916 {
		t.Fatalf("after a restart: %+v", s.Accounts)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("the data file is readable by others: %v", info.Mode())
	}

	if _, body = call(h, "GET", "/api/jobs.csv", ""); !strings.Contains(body, `'=HYPERLINK`) || !strings.Contains(body, ",0.916,0.916,Short 0.916 g fine,") {
		t.Fatalf("jobs: %s", body)
	}
	// A minus sign on a figure must stay a figure.
	if _, body = call(h, "GET", "/api/statement.csv?account="+url.QueryEscape(s.Accounts[0].Key), ""); !strings.Contains(body, ",-44.884,0.916,") {
		t.Fatalf("statement: %s", body)
	}
	if code, _ := call(h, "GET", "/api/statement.csv?account=9", ""); code != 404 {
		t.Fatalf("an unknown statement gave %d, not an error", code)
	}
}

func TestAnotherSiteCannotWrite(t *testing.T) {
	h := open(t, filepath.Join(t.TempDir(), "d.json"))
	if code, _ := call(h, "POST", "/api/entry", person, "Sec-Fetch-Site", "cross-site"); code != 403 {
		t.Fatalf("got %d", code)
	}
}

func TestDamagedFileStopsTheProgram(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	for _, raw := range []string{"", "{", "{}", `{"version":1}`, `{"version":1,"entries":[{"seq":2}]}`} {
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%q opened as if it were an empty ledger", raw)
		}
	}
}

func TestTwoCopiesDoNotOverwriteEachOther(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	first, second := open(t, path), open(t, path)
	if code, body := call(first, "POST", "/api/entry", person); code != 200 {
		t.Fatal(body)
	}
	code, body := call(second, "POST", "/api/entry", person)
	if code != 500 || !strings.Contains(body, "changed by something else") {
		t.Fatalf("the second copy wiped out the first: %d %s", code, body)
	}
	if _, body := call(second, "GET", "/api/state", ""); !strings.Contains(body, `"karigars":[]`) {
		t.Fatal("an unsaved entry is shown as saved")
	}
}
