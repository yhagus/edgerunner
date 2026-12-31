package platform_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/tests/support"
)

// Check access after the database commit but before Redis receives the
// terminal event. The callback runs synchronously in ChatUsecase.Delete.
type pendingDeletion struct {
	biz.LiveEvents
	beforeFinish func()
}

func (p pendingDeletion) Finish(ctx context.Context, subject, kind string, payload any) error {
	p.beforeFinish()
	return p.LiveEvents.Finish(ctx, subject, kind, payload)
}

func TestChatAccessDuringDeletion(t *testing.T) {
	t.Parallel()
	for _, revoke := range []bool{false, true} {
		name := "existing viewer"
		if revoke {
			name = "membership revoked"
		}
		t.Run(name, func(t *testing.T) {
			stack := support.NewStack(t, nil)
			c := newChatStage(t, stack, stack.Start(t, "api"))
			c.account = c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
			thread := c.thread(t)
			link := c.eventLink(t, thread.ID, c.account)
			stream := c.watch(t, thread.ID, c.account, "")
			store, err := data.NewStore(stack.OpenDB(t))
			if err != nil {
				t.Fatal(err)
			}
			checked := false
			events := pendingDeletion{
				LiveEvents: &data.LiveEvents{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"])},
				beforeFinish: func() {
					// A previously signed URL must no longer admit a new viewer.
					c.srv.Do(t, "GET", link, "", nil).WantError(t, 404, "NOT_FOUND")
					if revoke {
						c.srv.Unshare(t, c.project.ID, c.account)
						awaitStreamEnd(t, stream)
					}
					checked = true
				},
			}
			chats := biz.ChatUsecase{Repo: store, Events: events, Logger: slog.Default()}
			if err := chats.Delete(t.Context(), c.project.ID, c.account.ID, thread.ID); err != nil {
				t.Fatal(err)
			}
			if !checked {
				t.Fatal("deletion did not finish the stream")
			}
			if revoke {
				return
			}
			event := stream.take(t, 1)[0]
			var payload struct{ ThreadID string }
			if err := json.Unmarshal([]byte(event.Data), &payload); err != nil || event.Type != "deleted" || payload.ThreadID != thread.ID {
				t.Fatalf("last event = %+v, %v, want deleted for %s", event, err, thread.ID)
			}
			stream.wantEnd(t)
		})
	}
}
