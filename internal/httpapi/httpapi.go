package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"vyshbuild/internal/analyzer"
	"vyshbuild/internal/model"
	"vyshbuild/internal/store"
)

type StoreHandler struct{ service *store.Service }

func NewStoreHandler(s *store.Service) http.Handler {
	h := &StoreHandler{service: s}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/artifacts", h.save)
	mux.HandleFunc("/artifacts/", h.get)
	return logging(mux)
}
func (h *StoreHandler) save(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		method(w)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		errorJSON(w, http.StatusBadRequest, "invalid multipart form")
		return
	}
	f, header, err := r.FormFile("file")
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "field file is required")
		return
	}
	defer f.Close()
	a, err := h.service.Save(header.Filename, f)
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	jsonResponse(w, 201, a)
}
func (h *StoreHandler) get(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		method(w)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/artifacts/")
	if id == "" {
		errorJSON(w, 400, "artifact id is required")
		return
	}
	a, f, err := h.service.Open(id)
	if errors.Is(err, os.ErrNotExist) {
		errorJSON(w, 404, "artifact not found")
		return
	}
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	defer f.Close()
	w.Header().Set("Content-Disposition", `attachment; filename="`+a.Name+`"`)
	http.ServeContent(w, r, a.Name, a.UploadedAt, f)
}

type AnalyzeHandler struct {
	service  *analyzer.Service
	storeURL string
	client   *http.Client
}

func NewAnalyzeHandler(s *analyzer.Service, storeURL string) http.Handler {
	h := &AnalyzeHandler{service: s, storeURL: strings.TrimRight(storeURL, "/"), client: &http.Client{Timeout: 15 * time.Second}}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/analyze", h.analyze)
	mux.HandleFunc("/assignments/", h.reports)
	return logging(mux)
}
func (h *AnalyzeHandler) analyze(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		method(w)
		return
	}
	var req struct {
		Submission model.Submission `json:"submission"`
		Artifact   model.Artifact   `json:"artifact"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errorJSON(w, 400, "invalid JSON")
		return
	}
	report, err := h.service.Analyze(req.Submission, req.Artifact, h.artifactAvailable(r, req.Artifact.ID))
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	jsonResponse(w, 201, report)
}

func (h *AnalyzeHandler) artifactAvailable(r *http.Request, id string) bool {
	if id == "" || h.storeURL == "" {
		return false
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, h.storeURL+"/artifacts/"+url.PathEscape(id), nil)
	if err != nil {
		return false
	}
	response, err := h.client.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode == http.StatusOK
}
func (h *AnalyzeHandler) reports(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		method(w)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "assignments" || (parts[2] != "reports" && parts[2] != "dashboard") {
		errorJSON(w, 404, "route not found")
		return
	}
	assignment, err := url.PathUnescape(parts[1])
	if err != nil || assignment == "" {
		errorJSON(w, 400, "assignment id is required")
		return
	}
	reports, err := h.service.List(assignment)
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	if parts[2] == "dashboard" {
		dashboard(w, assignment, reports)
		return
	}
	jsonResponse(w, 200, map[string]any{"assignment": assignment, "reports": reports, "total": len(reports)})
}

var dashboardTemplate = template.Must(template.New("dashboard").Parse(`<!doctype html>
<html lang="ru">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>ВышBuild — {{.Assignment}}</title>
  <style>
    :root { color-scheme: light; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
    body { margin: 0; background: #f3f6fb; color: #172033; }
    main { max-width: 1100px; margin: 0 auto; padding: 40px 20px; }
    h1 { margin: 0 0 8px; font-size: 32px; }
    .subtitle { color: #64708a; margin-bottom: 24px; }
    .cards { display: flex; gap: 14px; flex-wrap: wrap; margin-bottom: 24px; }
    .card { background: white; border-radius: 14px; padding: 18px 22px; min-width: 140px; box-shadow: 0 4px 18px #17203312; }
    .value { display: block; font-size: 28px; font-weight: 700; }
    .label { color: #64708a; font-size: 13px; }
    .panel { background: white; border-radius: 14px; overflow: hidden; box-shadow: 0 4px 18px #17203312; }
    table { width: 100%; border-collapse: collapse; }
    th, td { padding: 14px 16px; text-align: left; border-bottom: 1px solid #e8ecf3; vertical-align: top; }
    th { background: #f8faff; color: #64708a; font-size: 12px; text-transform: uppercase; letter-spacing: .04em; }
    tr:last-child td { border-bottom: 0; }
    .status { display: inline-block; border-radius: 999px; padding: 5px 10px; font-weight: 600; font-size: 12px; }
    .passed { background: #dff7e8; color: #167447; }
    .failed { background: #ffe3e3; color: #b42318; }
    ul { margin: 0; padding-left: 18px; color: #4b5870; }
    .empty { padding: 28px; color: #64708a; text-align: center; }
    @media (max-width: 700px) { main { padding: 24px 10px; } .panel { overflow-x: auto; } table { min-width: 720px; } }
  </style>
</head>
<body>
<main>
  <h1>ВышBuild</h1>
  <div class="subtitle">Сводка проверки задания <strong>{{.Assignment}}</strong></div>
  <section class="cards">
    <div class="card"><span class="value">{{.Total}}</span><span class="label">всего сдач</span></div>
    <div class="card"><span class="value">{{.Passed}}</span><span class="label">успешных</span></div>
    <div class="card"><span class="value">{{.Failed}}</span><span class="label">неуспешных</span></div>
  </section>
  <section class="panel">
  {{if .Reports}}
    <table>
      <thead><tr><th>Студент</th><th>Статус</th><th>Артефакт</th><th>Детали проверки</th><th>Время</th></tr></thead>
      <tbody>{{range .Reports}}
        <tr>
          <td>{{.Student}}</td>
          <td><span class="status {{.Status}}">{{.Status}}</span></td>
          <td><code>{{.ArtifactID}}</code></td>
          <td><ul>{{range .Details}}<li>{{.}}</li>{{end}}</ul></td>
          <td>{{.CreatedAt}}</td>
        </tr>
      {{end}}</tbody>
    </table>
  {{else}}<div class="empty">По этому заданию пока нет сдач.</div>{{end}}
  </section>
</main>
</body>
</html>`))

type dashboardData struct {
	Assignment string
	Reports    []model.Report
	Total      int
	Passed     int
	Failed     int
}

func dashboard(w http.ResponseWriter, assignment string, reports []model.Report) {
	data := dashboardData{Assignment: assignment, Reports: reports, Total: len(reports)}
	for _, report := range reports {
		if report.Successful {
			data.Passed++
		} else {
			data.Failed++
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := dashboardTemplate.Execute(w, data); err != nil {
		log.Printf("render dashboard: %v", err)
	}
}

type GatewayHandler struct {
	storeURL, analyzeURL string
	client               *http.Client
}

func NewGatewayHandler(storeURL, analyzeURL string) http.Handler {
	h := &GatewayHandler{storeURL: strings.TrimRight(storeURL, "/"), analyzeURL: strings.TrimRight(analyzeURL, "/"), client: &http.Client{Timeout: 15 * time.Second}}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/submissions", h.submit)
	mux.HandleFunc("/assignments/", h.reports)
	return logging(mux)
}
func (h *GatewayHandler) submit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		method(w)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		errorJSON(w, 400, "invalid multipart form")
		return
	}
	student := strings.TrimSpace(r.FormValue("student"))
	assignment := strings.TrimSpace(r.FormValue("assignment"))
	if student == "" || assignment == "" {
		errorJSON(w, 400, "student and assignment are required")
		return
	}
	f, header, err := r.FormFile("file")
	if err != nil {
		errorJSON(w, 400, "field file is required")
		return
	}
	defer f.Close()
	var body strings.Builder
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", header.Filename)
	if err == nil {
		_, err = io.Copy(part, f)
	}
	if err == nil {
		err = mw.Close()
	}
	if err != nil {
		errorJSON(w, 500, "failed to prepare file for storage")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, h.storeURL+"/artifacts", strings.NewReader(body.String()))
	if err != nil {
		errorJSON(w, 502, "store unavailable")
		return
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := h.client.Do(req)
	if err != nil {
		errorJSON(w, 502, "store service is unavailable")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		errorJSON(w, 502, "store service rejected the artifact")
		return
	}
	var artifact model.Artifact
	if err := json.NewDecoder(resp.Body).Decode(&artifact); err != nil {
		errorJSON(w, 502, "invalid response from store service")
		return
	}
	sub := model.Submission{ID: newID(), Student: student, Assignment: assignment, ArtifactID: artifact.ID, CreatedAt: time.Now().UTC()}
	payload, _ := json.Marshal(map[string]any{"submission": sub, "artifact": artifact})
	analyzeReq, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, h.analyzeURL+"/analyze", strings.NewReader(string(payload)))
	analyzeReq.Header.Set("Content-Type", "application/json")
	analyzeResp, err := h.client.Do(analyzeReq)
	if err != nil {
		errorJSON(w, 502, "analyze service is unavailable")
		return
	}
	defer analyzeResp.Body.Close()
	if analyzeResp.StatusCode >= 300 {
		errorJSON(w, 502, "analyze service rejected the submission")
		return
	}
	var report model.Report
	if err := json.NewDecoder(analyzeResp.Body).Decode(&report); err != nil {
		errorJSON(w, 502, "invalid response from analyze service")
		return
	}
	jsonResponse(w, 201, model.SubmissionResult{Submission: sub, Report: report})
}
func (h *GatewayHandler) reports(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		method(w)
		return
	}
	target := h.analyzeURL + r.URL.Path
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	resp, err := h.client.Do(req)
	if err != nil {
		errorJSON(w, 502, "analyze service is unavailable")
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func health(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, 200, map[string]string{"status": "ok"})
}
func method(w http.ResponseWriter) { errorJSON(w, 405, "method not allowed") }
func jsonResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func errorJSON(w http.ResponseWriter, status int, message string) {
	jsonResponse(w, status, map[string]string{"error": message})
}
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(started))
	})
}
func newID() string { return fmt.Sprintf("%d", time.Now().UnixNano()) }
