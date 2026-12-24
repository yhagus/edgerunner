package server

import (
	"net/http"

	"github.com/gorilla/mux"

	"edgerunner/internal/biz"
	"edgerunner/internal/service"
)

// TestRunRoutes streams the live events of runs.
func TestRunRoutes(runs biz.TestRunUsecase) []RawRoute {
	return []RawRoute{{
		Operation: "test_runs.events", Path: service.TestRunEventsPath("{projectId}", "{id}"), Permission: "test_runs:read", Live: true,
		Serve: func(w http.ResponseWriter, r *http.Request) error {
			vars := mux.Vars(r)
			subject, err := runs.Watch(r.Context(), vars["projectId"], vars["id"])
			if err != nil {
				return err
			}
			return ServeLiveEvents(w, r, runs.Events, subject)
		},
	}}
}
