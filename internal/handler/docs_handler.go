package handler

import (
	_ "embed"
	"net/http"
)

//go:embed openapi.json
var openAPISpec []byte

type DocsHandler struct{}

func (h *DocsHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /openapi.json", h.HandleSpec)
	mux.HandleFunc("GET /docs", h.HandleScalarUI)
}

func (h *DocsHandler) HandleSpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(openAPISpec)
}

func (h *DocsHandler) HandleScalarUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<!doctype html>
<html>
  <head>
    <title>MyIF Capstone 5-A — API Docs</title>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
  </head>
  <body>
    <script id="api-reference" data-url="/openapi.json" data-configuration='{"withCredentials":true}'></script>
    <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
  </body>
</html>`))
}
