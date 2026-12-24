package server

import (
	"net/http"

	"github.com/gorilla/mux"

	"edgerunner/internal/biz"
	"edgerunner/internal/service"
)

// TestRunRoutes streams the live events and the live previews of runs. Pages of
// the origins in dashboards may open the previews.
func TestRunRoutes(runs biz.TestRunUsecase, dashboards []string) []RawRoute {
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
	}, {
		Operation: "test_runs.preview", Path: service.TestRunPreviewPath("{projectId}", "{id}"), Permission: "test_runs:read", Live: true,
		Serve: previews{runs: runs, dashboards: dashboards}.serve,
	}}
}
