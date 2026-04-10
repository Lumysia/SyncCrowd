package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"syncrowd/internal/model"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrAlreadyExists   = errors.New("already exists")
	ErrConflict        = errors.New("conflict")
	ErrInvalidState    = errors.New("invalid state")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrDependencyIssue = errors.New("dependency issue")
)

type Store struct {
	pool *pgxpool.Pool
}

type SystemStats struct {
	UsersTotal           int `json:"usersTotal"`
	RequestersTotal      int `json:"requestersTotal"`
	WorkersTotal         int `json:"workersTotal"`
	TasksTotal           int `json:"tasksTotal"`
	OpenTasks            int `json:"openTasks"`
	ClaimedTasks         int `json:"claimedTasks"`
	SubmittedTasks       int `json:"submittedTasks"`
	ApprovedTasks        int `json:"approvedTasks"`
	RejectedTasks        int `json:"rejectedTasks"`
	ExpiredClaimLeases   int `json:"expiredClaimLeases"`
	WorkersWithHeartbeat int `json:"workersWithHeartbeat"`
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (store *Store) CreateUser(ctx context.Context, email string, passwordHash string, role string) (model.User, error) {
	identifier := uuid.NewString()
	row := store.pool.QueryRow(ctx, `
		INSERT INTO users (id, email, password_hash, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email, password_hash, role, last_heartbeat_at, created_at, updated_at
	`, identifier, email, passwordHash, role)
	user, err := scanUser(row)
	if err != nil {
		if isUniqueViolation(err) {
			return model.User{}, ErrAlreadyExists
		}
		return model.User{}, err
	}
	return user, nil
}

func (store *Store) FindUserByEmail(ctx context.Context, email string) (model.User, error) {
	row := store.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, role, last_heartbeat_at, created_at, updated_at
		FROM users
		WHERE email = $1
	`, email)
	user, err := scanUser(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, err
	}
	return user, nil
}

func (store *Store) FindUserByID(ctx context.Context, userID string) (model.User, error) {
	row := store.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, role, last_heartbeat_at, created_at, updated_at
		FROM users
		WHERE id = $1
	`, userID)
	user, err := scanUser(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, err
	}
	return user, nil
}

func (store *Store) CreateTask(ctx context.Context, requesterID string, title string, payload string) (model.Task, error) {
	identifier := uuid.NewString()
	row := store.pool.QueryRow(ctx, `
		INSERT INTO tasks (id, requester_id, title, payload, status)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, requester_id, claimed_by, title, payload, result_text, status, claim_deadline, created_at, updated_at, submitted_at, reviewed_at
	`, identifier, requesterID, title, payload, model.TaskStatusOpen)
	return scanTask(row)
}

func (store *Store) ListRequesterTasks(ctx context.Context, requesterID string) ([]model.Task, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT id, requester_id, claimed_by, title, payload, result_text, status, claim_deadline, created_at, updated_at, submitted_at, reviewed_at
		FROM tasks
		WHERE requester_id = $1
		ORDER BY created_at DESC
	`, requesterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (store *Store) ListOpenTasks(ctx context.Context) ([]model.Task, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT id, requester_id, claimed_by, title, payload, result_text, status, claim_deadline, created_at, updated_at, submitted_at, reviewed_at
		FROM tasks
		WHERE status = $1
		ORDER BY created_at ASC
	`, model.TaskStatusOpen)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (store *Store) ListWorkerTasks(ctx context.Context, workerID string) ([]model.Task, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT id, requester_id, claimed_by, title, payload, result_text, status, claim_deadline, created_at, updated_at, submitted_at, reviewed_at
		FROM tasks
		WHERE claimed_by = $1
		ORDER BY updated_at DESC
	`, workerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (store *Store) ListActiveWorkers(ctx context.Context, activeWithin time.Duration) ([]model.WorkerSummary, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT
			u.id,
			u.email,
			u.last_heartbeat_at,
			COUNT(*) FILTER (WHERE t.status = $2) AS claimed_tasks,
			COUNT(*) FILTER (WHERE t.status = $3) AS submitted_tasks,
			COUNT(*) FILTER (WHERE t.status IN ($4, $5)) AS completed_tasks
		FROM users u
		LEFT JOIN tasks t ON t.claimed_by = u.id
		WHERE u.role = $1
		  AND u.last_heartbeat_at IS NOT NULL
		  AND u.last_heartbeat_at >= NOW() - $6::interval
		GROUP BY u.id, u.email, u.last_heartbeat_at
		ORDER BY u.last_heartbeat_at DESC, u.email ASC
	`, model.RoleWorker, model.TaskStatusClaimed, model.TaskStatusSubmitted, model.TaskStatusApproved, model.TaskStatusRejected, durationToInterval(activeWithin))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	workers := make([]model.WorkerSummary, 0)
	for rows.Next() {
		var worker model.WorkerSummary
		if err := rows.Scan(
			&worker.ID,
			&worker.Email,
			&worker.LastHeartbeatAt,
			&worker.ClaimedTasks,
			&worker.SubmittedTasks,
			&worker.CompletedTasks,
		); err != nil {
			return nil, err
		}
		workers = append(workers, worker)
	}
	return workers, rows.Err()
}

func (store *Store) ClaimTask(ctx context.Context, taskID string, workerID string, leaseDuration time.Duration) (model.Task, error) {
	row := store.pool.QueryRow(ctx, `
		UPDATE tasks
		SET status = $3,
		    claimed_by = $2,
		    claim_deadline = NOW() + $4::interval,
		    updated_at = NOW()
		WHERE id = $1 AND status = $5
		RETURNING id, requester_id, claimed_by, title, payload, result_text, status, claim_deadline, created_at, updated_at, submitted_at, reviewed_at
	`, taskID, workerID, model.TaskStatusClaimed, durationToInterval(leaseDuration), model.TaskStatusOpen)
	task, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Task{}, ErrConflict
		}
		return model.Task{}, err
	}
	return task, nil
}

func (store *Store) ClaimNextOpenTask(ctx context.Context, workerID string, leaseDuration time.Duration) (model.Task, error) {
	row := store.pool.QueryRow(ctx, `
		WITH next_task AS (
			SELECT id
			FROM tasks
			WHERE status = $1
			ORDER BY created_at ASC
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE tasks
		SET status = $2,
		    claimed_by = $3,
		    claim_deadline = NOW() + $4::interval,
		    updated_at = NOW()
		WHERE id = (SELECT id FROM next_task)
		RETURNING id, requester_id, claimed_by, title, payload, result_text, status, claim_deadline, created_at, updated_at, submitted_at, reviewed_at
	`, model.TaskStatusOpen, model.TaskStatusClaimed, workerID, durationToInterval(leaseDuration))
	task, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Task{}, ErrNotFound
		}
		return model.Task{}, err
	}
	return task, nil
}

func (store *Store) SubmitTaskResult(ctx context.Context, taskID string, workerID string, resultText string) (model.Task, error) {
	row := store.pool.QueryRow(ctx, `
		UPDATE tasks
		SET status = $4,
		    result_text = $3,
		    submitted_at = NOW(),
		    updated_at = NOW(),
		    claim_deadline = NULL
		WHERE id = $1 AND claimed_by = $2 AND status = $5
		RETURNING id, requester_id, claimed_by, title, payload, result_text, status, claim_deadline, created_at, updated_at, submitted_at, reviewed_at
	`, taskID, workerID, resultText, model.TaskStatusSubmitted, model.TaskStatusClaimed)
	task, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Task{}, ErrConflict
		}
		return model.Task{}, err
	}
	return task, nil
}

func (store *Store) ReviewTask(ctx context.Context, taskID string, requesterID string, approve bool) (model.Task, error) {
	status := model.TaskStatusRejected
	if approve {
		status = model.TaskStatusApproved
	}
	row := store.pool.QueryRow(ctx, `
		UPDATE tasks
		SET status = $3,
		    reviewed_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1 AND requester_id = $2 AND status = $4
		RETURNING id, requester_id, claimed_by, title, payload, result_text, status, claim_deadline, created_at, updated_at, submitted_at, reviewed_at
	`, taskID, requesterID, status, model.TaskStatusSubmitted)
	task, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Task{}, ErrConflict
		}
		return model.Task{}, err
	}
	return task, nil
}

func (store *Store) TouchWorkerAndExtendClaims(ctx context.Context, workerID string, leaseDuration time.Duration) error {
	batch := &pgx.Batch{}
	batch.Queue(`UPDATE users SET last_heartbeat_at = NOW(), updated_at = NOW() WHERE id = $1 AND role = $2`, workerID, model.RoleWorker)
	batch.Queue(`
		UPDATE tasks
		SET claim_deadline = NOW() + $2::interval,
		    updated_at = NOW()
		WHERE claimed_by = $1 AND status = $3
	`, workerID, durationToInterval(leaseDuration), model.TaskStatusClaimed)
	results := store.pool.SendBatch(ctx, batch)
	defer results.Close()
	command, err := results.Exec()
	if err != nil {
		return err
	}
	if command.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := results.Exec(); err != nil {
		return err
	}
	return nil
}

func (store *Store) ReleaseExpiredClaims(ctx context.Context) (int64, error) {
	command, err := store.pool.Exec(ctx, `
		UPDATE tasks
		SET status = $1,
		    claimed_by = NULL,
		    claim_deadline = NULL,
		    updated_at = NOW()
		WHERE status = $2 AND claim_deadline < NOW()
	`, model.TaskStatusOpen, model.TaskStatusClaimed)
	if err != nil {
		return 0, err
	}
	return command.RowsAffected(), nil
}

func (store *Store) SystemStats(ctx context.Context) (SystemStats, error) {
	row := store.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users) AS users_total,
			(SELECT COUNT(*) FROM users WHERE role = $1) AS requesters_total,
			(SELECT COUNT(*) FROM users WHERE role = $2) AS workers_total,
			(SELECT COUNT(*) FROM tasks) AS tasks_total,
			(SELECT COUNT(*) FROM tasks WHERE status = $3) AS open_tasks,
			(SELECT COUNT(*) FROM tasks WHERE status = $4) AS claimed_tasks,
			(SELECT COUNT(*) FROM tasks WHERE status = $5) AS submitted_tasks,
			(SELECT COUNT(*) FROM tasks WHERE status = $6) AS approved_tasks,
			(SELECT COUNT(*) FROM tasks WHERE status = $7) AS rejected_tasks,
			(SELECT COUNT(*) FROM tasks WHERE status = $4 AND claim_deadline < NOW()) AS expired_claim_leases,
			(SELECT COUNT(*) FROM users WHERE role = $2 AND last_heartbeat_at IS NOT NULL) AS workers_with_heartbeat
	`, model.RoleRequester, model.RoleWorker, model.TaskStatusOpen, model.TaskStatusClaimed, model.TaskStatusSubmitted, model.TaskStatusApproved, model.TaskStatusRejected)

	var stats SystemStats
	err := row.Scan(
		&stats.UsersTotal,
		&stats.RequestersTotal,
		&stats.WorkersTotal,
		&stats.TasksTotal,
		&stats.OpenTasks,
		&stats.ClaimedTasks,
		&stats.SubmittedTasks,
		&stats.ApprovedTasks,
		&stats.RejectedTasks,
		&stats.ExpiredClaimLeases,
		&stats.WorkersWithHeartbeat,
	)
	return stats, err
}

func durationToInterval(duration time.Duration) string {
	return duration.String()
}

func isUniqueViolation(err error) bool {
	var pgError interface{ SQLState() string }
	if errors.As(err, &pgError) {
		return pgError.SQLState() == "23505"
	}
	return false
}

type userScanner interface {
	Scan(dest ...any) error
}

func scanUser(scanner userScanner) (model.User, error) {
	var user model.User
	err := scanner.Scan(&user.ID, &user.Email, &user.PasswordHash, &user.Role, &user.LastHeartbeatAt, &user.CreatedAt, &user.UpdatedAt)
	return user, err
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner taskScanner) (model.Task, error) {
	var task model.Task
	err := scanner.Scan(
		&task.ID,
		&task.RequesterID,
		&task.ClaimedBy,
		&task.Title,
		&task.Payload,
		&task.ResultText,
		&task.Status,
		&task.ClaimDeadline,
		&task.CreatedAt,
		&task.UpdatedAt,
		&task.SubmittedAt,
		&task.ReviewedAt,
	)
	return task, err
}

func scanTasks(rows pgx.Rows) ([]model.Task, error) {
	tasks := make([]model.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}
