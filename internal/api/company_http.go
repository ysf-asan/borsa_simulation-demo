package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"borsa-oyunu/internal/database"
)

// HandleCompanyProfile GET /api/company/{SYMBOL} — tam şirket kartı (DB veya paper fallback).
func HandleCompanyProfile(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	raw := strings.TrimPrefix(r.URL.Path, "/api/company/")
	raw = strings.Trim(raw, "/")
	if raw == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "sembol gerekli"})
		return
	}

	payload, err := database.CompanyDetailResponse(raw)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(payload)
}
