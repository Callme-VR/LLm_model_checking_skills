package model

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
)

type Status string

const (
	StatusSaved        Status = "saved"
	StatusApplied      Status = "applied"
	StatusInterviewing Status = "interviewing"
	StatusOffer        Status = "offer"
	StatusRejected     Status = "rejected"
)

var validStatuses = []Status{
	StatusSaved,
	StatusApplied,
	StatusInterviewing,
	StatusOffer,
	StatusRejected,
}

func IsValidStatus(s Status) bool {
	return slices.Contains(validStatuses, s)
}

type Application struct {
	ID         string    `json:"id"`
	Company    string    `json:"company"`
	Role       string    `json:"role"`
	Status     Status    `json:"status"`
	Link       string    `json:"link,omitempty"`
	Salary     string    `json:"salary,omitempty"`
	Notes      string    `json:"notes,omitempty"`
	MatchScore int       `json:"match_score"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type CreateApplicationRequest struct {
	Company    string `json:"company"`
	Role       string `json:"role"`
	Status     Status `json:"status"`
	Link       string `json:"link"`
	Salary     string `json:"salary"`
	Notes      string `json:"notes"`
	MatchScore int    `json:"match_score"`
}

func (r *CreateApplicationRequest) NormalizeAndValidate() error {
	r.Company = strings.TrimSpace(r.Company)
	r.Role = strings.TrimSpace(r.Role)
	r.Link = strings.TrimSpace(r.Link)
	r.Salary = strings.TrimSpace(r.Salary)
	r.Notes = strings.TrimSpace(r.Notes)
	if r.Status == "" {
		r.Status = StatusSaved
	}

	if r.Company == "" {
		return errors.New("company is required")
	}
	if r.Role == "" {
		return errors.New("role is required")
	}
	if !IsValidStatus(r.Status) {
		return errors.New("status must be one of: saved, applied, interviewing, offer, rejected")
	}
	if r.MatchScore < 0 || r.MatchScore > 100 {
		return errors.New("match_score must be between 0 and 100")
	}
	if err := validateURL(r.Link); err != nil {
		return err
	}
	return nil
}

type UpdateApplicationRequest struct {
	Company    *string `json:"company"`
	Role       *string `json:"role"`
	Status     *Status `json:"status"`
	Link       *string `json:"link"`
	Salary     *string `json:"salary"`
	Notes      *string `json:"notes"`
	MatchScore *int    `json:"match_score"`
}

func (r *UpdateApplicationRequest) Validate() error {
	if r.Company != nil {
		v := strings.TrimSpace(*r.Company)
		if v == "" {
			return errors.New("company cannot be empty")
		}
		*r.Company = v
	}
	if r.Role != nil {
		v := strings.TrimSpace(*r.Role)
		if v == "" {
			return errors.New("role cannot be empty")
		}
		*r.Role = v
	}
	if r.Status != nil && !IsValidStatus(*r.Status) {
		return errors.New("status must be one of: saved, applied, interviewing, offer, rejected")
	}
	if r.MatchScore != nil && (*r.MatchScore < 0 || *r.MatchScore > 100) {
		return errors.New("match_score must be between 0 and 100")
	}
	if r.Link != nil {
		v := strings.TrimSpace(*r.Link)
		if err := validateURL(v); err != nil {
			return err
		}
		*r.Link = v
	}
	if r.Salary != nil {
		v := strings.TrimSpace(*r.Salary)
		*r.Salary = v
	}
	if r.Notes != nil {
		v := strings.TrimSpace(*r.Notes)
		*r.Notes = v
	}
	return nil
}

type PipelineStats struct {
	Total           int            `json:"total"`
	ByStatus        map[Status]int `json:"by_status"`
	AvgMatchScore   float64        `json:"avg_match_score"`
	ActivePipelines int            `json:"active_pipelines"`
}

func validateURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("link must be a valid http or https URL")
	}
	return nil
}
