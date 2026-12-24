package api

import (
	"context"
	"net/http"

	"github.com/syntopica/worker/internal/jobs"
)

func adminClearCooldown(ctx context.Context, r *request) (httpStatus int, payload any, failure error) {
	err := jobs.ClearCooldown(ctx, r.store, r.id, r.principal.Name, r.now)
	return http.StatusOK, map[string]string{"cleared": r.id}, err
}
