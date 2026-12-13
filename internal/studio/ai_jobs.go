package studioapp

import "net/http"

func (a *studio) planRoute(w http.ResponseWriter, r *http.Request) {
	ctx, done, release, ok := a.admitHTTPJob(w, r)
	if !ok {
		return
	}
	defer done()
	defer release()

	var request PlanRequest
	if !readSizedBody(w, r, &request, maxHTTPJobPayloadBytes) {
		return
	}
	settings, key, err := a.settings.forRequest()
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	plan, err := a.ai.plan(ctx, settings, key, request)
	if err != nil {
		failureWithUsage(w, http.StatusUnprocessableEntity, err, plan.Usage)
		return
	}
	reply(w, http.StatusOK, plan)
}
