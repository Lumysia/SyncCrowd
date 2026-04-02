package taskservice

import (
	"sync"
	"testing"
	"time"

	"syncrowd/internal/model"
)

type memoryTaskStore struct {
	mutex sync.Mutex
	task  model.Task
	lease time.Duration
}

func (store *memoryTaskStore) Claim(workerID string, leaseDuration time.Duration) bool {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.lease = leaseDuration
	if store.task.Status != model.TaskStatusOpen {
		return false
	}
	store.task.Status = model.TaskStatusClaimed
	store.task.ClaimedBy = &workerID
	deadline := time.Now().Add(leaseDuration)
	store.task.ClaimDeadline = &deadline
	return true
}

func (store *memoryTaskStore) ReleaseIfExpired(currentTime time.Time) bool {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if store.task.Status != model.TaskStatusClaimed || store.task.ClaimDeadline == nil || !store.task.ClaimDeadline.Before(currentTime) {
		return false
	}
	store.task.Status = model.TaskStatusOpen
	store.task.ClaimedBy = nil
	store.task.ClaimDeadline = nil
	return true
}

func TestConcurrentClaimAllowsSingleWinner(t *testing.T) {
	memoryStore := &memoryTaskStore{task: model.Task{ID: "task-1", Status: model.TaskStatusOpen}}
	workerCount := 32
	leaseDuration := 30 * time.Second
	results := make(chan bool, workerCount)
	var waitGroup sync.WaitGroup
	for index := 0; index < workerCount; index++ {
		waitGroup.Add(1)
		go func(workerID string) {
			defer waitGroup.Done()
			results <- memoryStore.Claim(workerID, leaseDuration)
		}("worker")
	}
	waitGroup.Wait()
	close(results)
	successCount := 0
	for result := range results {
		if result {
			successCount++
		}
	}
	if successCount != 1 {
		t.Fatalf("expected exactly one successful claim, got %d", successCount)
	}
}

func TestLeaseExpiryReleasesTask(t *testing.T) {
	workerID := "worker-1"
	expiredAt := time.Now().Add(-time.Second)
	memoryStore := &memoryTaskStore{task: model.Task{ID: "task-1", Status: model.TaskStatusClaimed, ClaimedBy: &workerID, ClaimDeadline: &expiredAt}}
	released := memoryStore.ReleaseIfExpired(time.Now())
	if !released {
		t.Fatal("expected claim release")
	}
	if memoryStore.task.Status != model.TaskStatusOpen {
		t.Fatalf("expected task status open, got %s", memoryStore.task.Status)
	}
}
