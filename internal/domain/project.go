package domain

import "time"

// Project groups deployments. They are built from its Git repository, or from
// uploaded folders.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Repository is empty if the project only takes uploads.
	Repository string    `json:"repository"`
	CreatedAt  time.Time `json:"created_at"`
}

// Branch is a branch of a project's repository, as the Git host reports it.
type Branch struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
	// Default marks the repository's default branch.
	Default bool `json:"default,omitempty"`
}
