package data

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
)

const (
	chatTurnTask = "chat:turn"
	// chatQueue has its own workers, because a turn takes minutes.
	chatQueue = "chat"
	// chatTurnRetries and chatTurnRetryDelay cover database and Redis errors
	// before and after a turn, and outlast the lease of a worker that died. The
	// agent never runs twice: see biz.ChatTurnRunner.
	chatTurnRetries    = 20
	chatTurnRetryDelay = 5 * time.Second
)

// ChatTurnQueue implements biz.ChatTurnQueue.
type ChatTurnQueue struct {
	client    *asynq.Client
	inspector *asynq.Inspector
}

// NewChatTurnQueue connects lazily to logical database db of Redis at addr.
// Close releases the connections.
func NewChatTurnQueue(addr string, db int) *ChatTurnQueue {
	return &ChatTurnQueue{client: asynq.NewClient(queueRedis(addr, db)), inspector: asynq.NewInspector(queueRedis(addr, db))}
}

func (q *ChatTurnQueue) Close() error { return errors.Join(q.client.Close(), q.inspector.Close()) }

// EnqueueTurn implements biz.ChatTurnQueue.
func (q *ChatTurnQueue) EnqueueTurn(ctx context.Context, turnID string) error {
	task := asynq.NewTask(chatTurnTask, []byte(turnID), asynq.TaskID(turnID), asynq.Queue(chatQueue), asynq.MaxRetry(chatTurnRetries), asynq.Timeout(noTaskTimeout))
	_, err := q.client.EnqueueContext(ctx, task)
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		err = q.revive(turnID)
	}
	if err != nil {
		return fmt.Errorf("enqueue chat turn: %w", err)
	}
	return nil
}

// revive runs the task of a turn again if it used up its retries.
func (q *ChatTurnQueue) revive(turnID string) error {
	info, err := q.inspector.GetTaskInfo(chatQueue, turnID)
	if errors.Is(err, asynq.ErrTaskNotFound) {
		return nil // It has just been processed.
	}
	if err != nil || info.State != asynq.TaskStateArchived {
		return err
	}
	return q.inspector.RunTask(chatQueue, turnID)
}

// NewChatTurnWorker prepares a worker that passes the IDs of queued turns to
// run. When it stops, it interrupts running turns and waits until their ends are
// stored.
func NewChatTurnWorker(addr string, db int, logger *slog.Logger, run func(context.Context, string) error) *TaskWorker {
	return newTaskWorker(addr, db, logger, taskOptions{queue: chatQueue, concurrency: runnerTasks, component: "chat",
		span: "chat.turn", id: "chat_turn.id", failure: "chat turn not finished",
		retryDelay: chatTurnRetryDelay, interrupt: true, shutdownTimeout: 12 * time.Second}, run) // Kratos waits for 15.
}
