package server

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/gorilla/mux"

	"edgerunner/internal/biz"
	"edgerunner/internal/service"
)

// ChatRoutes streams the live events of the Chat Threads in chats to their
// creators.
func ChatRoutes(chats biz.ChatUsecase) []RawRoute {
	return []RawRoute{{
		Operation: "chat_threads.events", Path: service.ChatEventsPath("{projectId}", "{id}"),
		Permission: "chat_threads:read", Live: true,
		Check: func(ctx context.Context, vars map[string]string) error {
			projectID, threadID := vars["projectId"], vars["id"]
			if uuid.Validate(projectID) != nil || uuid.Validate(threadID) != nil {
				return biz.NotFound
			}
			_, err := chats.Repo.ChatThread(ctx, projectID, service.Current(ctx).Profile.ID, threadID)
			return err
		},
		Serve: func(w http.ResponseWriter, r *http.Request) error {
			return ServeLiveEvents(w, r, chats.Events, biz.ChatSubject(mux.Vars(r)["id"]))
		},
	}}
}
