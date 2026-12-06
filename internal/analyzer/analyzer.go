package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"vyshbuild/internal/model"
)

type Service struct {
	root string
	mu   sync.RWMutex
}

func New(root string) (*Service, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	return &Service{root: root}, nil
}

func (s *Service) Analyze(sub model.Submission, artifact model.Artifact) (model.Report, error) {
	if artifact.Path == "" {
		return model.Report{}, errors.New("artifact path is empty")
	}
	details := make([]string, 0, 4)
	success := true
	if artifact.Size == 0 {
		success = false
		details = append(details, "файл пустой")
	} else {
		details = append(details, "файл не пустой")
	}
	if ext := strings.ToLower(filepath.Ext(artifact.Name)); ext == ".zip" || ext == ".tar" || ext == ".gz" {
		details = append(details, "архив принят к эвристической проверке")
	} else {
		details = append(details, "расширение файла не архивное; проверка выполнена по базовым правилам")
	}
	if _, err := os.Stat(artifact.Path); err != nil {
		success = false
		details = append(details, "сохранённый артефакт недоступен")
	} else {
		details = append(details, "сохранённый артефакт доступен")
	}
	status := "failed"
	if success {
		status = "passed"
	}
	report := model.Report{ID: newID(), SubmissionID: sub.ID, Student: sub.Student, Assignment: sub.Assignment, ArtifactID: artifact.ID, Status: status, Successful: success, Details: details, CreatedAt: now()}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return model.Report{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.WriteFile(filepath.Join(s.root, report.ID+".json"), b, 0o644); err != nil {
		return model.Report{}, err
	}
	return report, nil
}

func (s *Service) List(assignment string) ([]model.Report, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	result := make([]model.Report, 0)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.root, entry.Name()))
		if err != nil {
			return nil, err
		}
		var r model.Report
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		if r.Assignment == assignment {
			result = append(result, r)
		}
	}
	return result, nil
}

func newID() string { return fmt.Sprintf("%d", now().UnixNano()) }

var now = func() time.Time { return time.Now().UTC() }
