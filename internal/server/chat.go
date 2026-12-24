package server

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/gorilla/mux"

	"edgerunner/internal/biz"
	"edgerunner/internal/service"
)

// ChatRoutes streams the live events of the Chat Threads in chats.
func ChatRoutes(chats biz.ChatUsecase) []RawRoute {
	return []RawRoute{{
		Operation: "chat_threads.events", Path: service.ChatEventsPath("{projectId}", "{id}"),
		Permission: "chat_threads:read", Live: true,
		Serve: func(w http.ResponseWriter, r *http.Request) error {
			projectID, threadID := mux.Vars(r)["projectId"], mux.Vars(r)["id"]
			if uuid.Validate(projectID) != nil || uuid.Validate(threadID) != nil {
				return biz.NotFound
			}
			thread, err := chats.Repo.ChatThread(r.Context(), projectID, threadID)
			if err != nil {
				return err
			}
			return ServeLiveEvents(w, r, chats.Events, biz.ChatSubject(thread.ID))
		},
	}}
}
