package client

import (
	"context"
	"net/http"
	"net/url"
)

// ClearCooldown removes one runner cooldown, named "runner" or "runner:model" as status prints it.
func (c *Client) ClearCooldown(ctx context.Context, runner string) error {
	return c.call(ctx, http.MethodPost, "/v1/admin/cooldowns/"+url.PathEscape(runner)+"/clear", struct{}{}, nil)
}
