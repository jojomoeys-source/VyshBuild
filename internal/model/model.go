package model

import "time"

type Artifact struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	Size       int64     `json:"size"`
	UploadedAt time.Time `json:"uploaded_at"`
}

type Submission struct {
	ID         string    `json:"id"`
	Student    string    `json:"student"`
	Assignment string    `json:"assignment"`
	ArtifactID string    `json:"artifact_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type Report struct {
	ID           string    `json:"id"`
	SubmissionID string    `json:"submission_id"`
	Student      string    `json:"student"`
	Assignment   string    `json:"assignment"`
	ArtifactID   string    `json:"artifact_id"`
	Status       string    `json:"status"`
	Successful   bool      `json:"successful"`
	Details      []string  `json:"details"`
	CreatedAt    time.Time `json:"created_at"`
}

type SubmissionResult struct {
	Submission Submission `json:"submission"`
	Report     Report     `json:"report"`
}
