package handlers

import (
	"context"
	"log"
	"net/http"
)

// Pinger reports whether a dependency is reachable.
type Pinger interface {
	Ping(context.Context) error
}

type healthResponse struct {
	Status string `json:"status"`
	Cache  string `json:"cache"`
}

// Health answers 200 while the server is running. The cache state is only
// informational, because reports are served without the cache too.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	response := healthResponse{Status: "ok", Cache: "ok"}

	if err := h.cache.Ping(r.Context()); err != nil {
		log.Printf("Cache health check failed: %v", err)
		response.Cache = "unavailable"
	}

	writeJSON(w, response)
}
