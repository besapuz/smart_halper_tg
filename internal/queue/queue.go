package queue

import (
	"sync"
	"time"
)

// Task представляет задачу на обработку
type Task struct {
	ID        string
	UserID    int64
	ChatID    int64
	FileData  []byte
	FileName  string
	MessageID int
	Status    string
	CreatedAt time.Time
}

// Queue представляет очередь задач
type Queue struct {
	tasks []*Task
	mu    sync.RWMutex
}

// NewQueue создает новую очередь
func NewQueue() *Queue {
	return &Queue{
		tasks: make([]*Task, 0),
	}
}

// Add добавляет задачу в очередь
func (q *Queue) Add(task *Task) {
	q.mu.Lock()
	defer q.mu.Unlock()

	task.ID = time.Now().Format("20060102150405") + "-pending"
	task.Status = "pending"
	task.CreatedAt = time.Now()
	q.tasks = append(q.tasks, task)
}

// GetPendingTasks возвращает все ожидающие задачи
func (q *Queue) GetPendingTasks() []*Task {
	q.mu.RLock()
	defer q.mu.RUnlock()

	var pending []*Task
	for _, task := range q.tasks {
		if task.Status == "pending" {
			pending = append(pending, task)
		}
	}
	return pending
}

// MarkCompleted отмечает задачу как выполненную
func (q *Queue) MarkCompleted(task *Task) {
	q.mu.Lock()
	defer q.mu.Unlock()

	for i, t := range q.tasks {
		if t.ID == task.ID {
			q.tasks[i].Status = "completed"
			break
		}
	}
}

// MarkFailed отмечает задачу как неудачную
func (q *Queue) MarkFailed(task *Task) {
	q.mu.Lock()
	defer q.mu.Unlock()

	for i, t := range q.tasks {
		if t.ID == task.ID {
			q.tasks[i].Status = "failed"
			break
		}
	}
}
