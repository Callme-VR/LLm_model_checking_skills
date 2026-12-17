package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"jobpulse/internal/model"
)

var ErrNotFound = errors.New("application not found")

type ListFilter struct {
	Status model.Status
	Query  string
	Limit  int
	Offset int
}

type Store struct {
	mu       sync.RWMutex
	items    map[string]model.Application
	dataFile string
}

func New(dataFile string) (*Store, error) {
	s := &Store{
		items:    make(map[string]model.Application),
		dataFile: dataFile,
	}
	if dataFile != "" {
		if err := s.loadFromDisk(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Create(req model.CreateApplicationRequest) (model.Application, error) {
	now := time.Now().UTC()
	app := model.Application{
		ID:         newID(),
		Company:    req.Company,
		Role:       req.Role,
		Status:     req.Status,
		Link:       req.Link,
		Salary:     req.Salary,
		Notes:      req.Notes,
		MatchScore: req.MatchScore,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	s.mu.Lock()
	s.items[app.ID] = app
	err := s.persistLocked()
	s.mu.Unlock()
	if err != nil {
		return model.Application{}, err
	}
	return app, nil
}

func (s *Store) Get(id string) (model.Application, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	app, ok := s.items[id]
	if !ok {
		return model.Application{}, ErrNotFound
	}
	return app, nil
}

func (s *Store) List(filter ListFilter) ([]model.Application, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]model.Application, 0, len(s.items))
	for _, app := range s.items {
		if filter.Status != "" && app.Status != filter.Status {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(app.Company), q) && !strings.Contains(strings.ToLower(app.Role), q) {
			continue
		}
		matched = append(matched, app)
	}

	sort.Slice(matched, func(i, j int) bool {
		if matched[i].UpdatedAt.Equal(matched[j].UpdatedAt) {
			return matched[i].ID < matched[j].ID
		}
		return matched[i].UpdatedAt.After(matched[j].UpdatedAt)
	})

	total := len(matched)
	if filter.Offset >= total {
		return []model.Application{}, total
	}
	end := total
	if filter.Limit > 0 && filter.Offset+filter.Limit < end {
		end = filter.Offset + filter.Limit
	}
	return matched[filter.Offset:end], total
}

func (s *Store) Update(id string, req model.UpdateApplicationRequest) (model.Application, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	app, ok := s.items[id]
	if !ok {
		return model.Application{}, ErrNotFound
	}

	if req.Company != nil {
		app.Company = *req.Company
	}
	if req.Role != nil {
		app.Role = *req.Role
	}
	if req.Status != nil {
		app.Status = *req.Status
	}
	if req.Link != nil {
		app.Link = *req.Link
	}
	if req.Salary != nil {
		app.Salary = *req.Salary
	}
	if req.Notes != nil {
		app.Notes = *req.Notes
	}
	if req.MatchScore != nil {
		app.MatchScore = *req.MatchScore
	}
	app.UpdatedAt = time.Now().UTC()

	s.items[id] = app
	if err := s.persistLocked(); err != nil {
		return model.Application{}, err
	}
	return app, nil
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.items[id]; !ok {
		return ErrNotFound
	}
	delete(s.items, id)
	return s.persistLocked()
}

func (s *Store) Stats() model.PipelineStats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	byStatus := map[model.Status]int{
		model.StatusSaved:        0,
		model.StatusApplied:      0,
		model.StatusInterviewing: 0,
		model.StatusOffer:        0,
		model.StatusRejected:     0,
	}

	var scoreSum int
	for _, app := range s.items {
		byStatus[app.Status]++
		scoreSum += app.MatchScore
	}

	total := len(s.items)
	var avg float64
	if total > 0 {
		avg = float64(scoreSum) / float64(total)
	}

	return model.PipelineStats{
		Total:           total,
		ByStatus:        byStatus,
		AvgMatchScore:   avg,
		ActivePipelines: byStatus[model.StatusApplied] + byStatus[model.StatusInterviewing],
	}
}

func (s *Store) loadFromDisk() error {
	raw, err := os.ReadFile(s.dataFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}

	var apps []model.Application
	if err := json.Unmarshal(raw, &apps); err != nil {
		return err
	}
	for _, app := range apps {
		s.items[app.ID] = app
	}
	return nil
}

func (s *Store) persistLocked() error {
	if s.dataFile == "" {
		return nil
	}
	dir := filepath.Dir(s.dataFile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	apps := make([]model.Application, 0, len(s.items))
	for _, app := range s.items {
		apps = append(apps, app)
	}
	payload, err := json.MarshalIndent(apps, "", "  ")
	if err != nil {
		return err
	}

	// Write to a sibling temp file and rename so crashes never leave a half-written JSON snapshot.
	tmpFile, err := os.CreateTemp(dir, "jobpulse-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(payload); err != nil {
		tmpFile.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, s.dataFile)
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("150405.000")))
	}
	return hex.EncodeToString(b[:])
}
