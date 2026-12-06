package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"vyshbuild/internal/model"
)

type Service struct {
	root string
	mu   sync.RWMutex
}

func New(root string) (*Service, error) {
	if err := os.MkdirAll(filepath.Join(root, "artifacts"), 0o755); err != nil {
		return nil, err
	}
	return &Service{root: root}, nil
}

func (s *Service) Save(name string, src io.Reader) (model.Artifact, error) {
	if name == "" {
		return model.Artifact{}, errors.New("file name is required")
	}
	id := newID()
	path := filepath.Join(s.root, "artifacts", id+"-"+filepath.Base(name))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return model.Artifact{}, err
	}
	size, copyErr := io.Copy(f, src)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(path)
		if copyErr != nil {
			return model.Artifact{}, copyErr
		}
		return model.Artifact{}, closeErr
	}
	a := model.Artifact{ID: id, Name: filepath.Base(name), Path: path, Size: size, UploadedAt: now()}
	if err := s.writeMetadata(a); err != nil {
		_ = os.Remove(path)
		return model.Artifact{}, err
	}
	return a, nil
}

func (s *Service) Get(id string) (model.Artifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, err := os.ReadFile(filepath.Join(s.root, "artifacts", id+".json"))
	if os.IsNotExist(err) {
		return model.Artifact{}, os.ErrNotExist
	}
	if err != nil {
		return model.Artifact{}, err
	}
	var a model.Artifact
	if err := json.Unmarshal(b, &a); err != nil {
		return model.Artifact{}, err
	}
	return a, nil
}

func (s *Service) Open(id string) (model.Artifact, *os.File, error) {
	a, err := s.Get(id)
	if err != nil {
		return model.Artifact{}, nil, err
	}
	f, err := os.Open(a.Path)
	if err != nil {
		return model.Artifact{}, nil, err
	}
	return a, f, nil
}

func (s *Service) writeMetadata(a model.Artifact) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.root, "artifacts", a.ID+".json"), b, 0o644)
}

func newID() string { return fmt.Sprintf("%d", now().UnixNano()) }

var now = func() time.Time { return time.Now().UTC() }
