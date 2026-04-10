package model

import "time"

const (
	RoleRequester = "requester"
	RoleWorker    = "worker"
)

const (
	TaskStatusOpen      = "open"
	TaskStatusClaimed   = "claimed"
	TaskStatusSubmitted = "submitted"
	TaskStatusApproved  = "approved"
	TaskStatusRejected  = "rejected"
)

type User struct {
	ID              string     `json:"id"`
	Email           string     `json:"email"`
	PasswordHash    string     `json:"-"`
	Role            string     `json:"role"`
	LastHeartbeatAt *time.Time `json:"lastHeartbeatAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type Task struct {
	ID            string     `json:"id"`
	RequesterID   string     `json:"requesterId"`
	ClaimedBy     *string    `json:"claimedBy,omitempty"`
	Title         string     `json:"title"`
	Payload       string     `json:"payload"`
	ResultText    *string    `json:"resultText,omitempty"`
	Status        string     `json:"status"`
	ClaimDeadline *time.Time `json:"claimDeadline,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	SubmittedAt   *time.Time `json:"submittedAt,omitempty"`
	ReviewedAt    *time.Time `json:"reviewedAt,omitempty"`
}

type Session struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

type WorkerSummary struct {
	ID              string     `json:"id"`
	Email           string     `json:"email"`
	LastHeartbeatAt *time.Time `json:"lastHeartbeatAt,omitempty"`
	ClaimedTasks    int        `json:"claimedTasks"`
	SubmittedTasks  int        `json:"submittedTasks"`
	CompletedTasks  int        `json:"completedTasks"`
}
