package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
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

func dashboard(w http.ResponseWriter, assignment string, reports []model.Report) {
	passed := 0
	for _, report := range reports {
		if report.Successful {
			passed++
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "ВышBuild — сводка задания %s\n", assignment)
	fmt.Fprintf(w, "Всего сдач: %d | Успешных: %d | Неуспешных: %d\n\n", len(reports), passed, len(reports)-passed)
	if len(reports) == 0 {
		fmt.Fprintln(w, "Сдач пока нет.")
		return
	}
	for i, report := range reports {
		fmt.Fprintf(w, "%d. %s — %s (%s)\n", i+1, report.Student, report.Status, report.CreatedAt.Format(time.RFC3339))
		fmt.Fprintf(w, "   Артефакт: %s\n", report.ArtifactID)
		for _, detail := range report.Details {
			fmt.Fprintf(w, "   - %s\n", detail)
		}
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
