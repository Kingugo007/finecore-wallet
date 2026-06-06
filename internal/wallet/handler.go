package wallet

import (
	"encoding/json"
	"errors"
	"net/http"
)

// Handler adapts HTTP to the Service. It is the only layer that knows about
// http.ResponseWriter, status codes, and JSON encoding.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Routes registers the wallet endpoints on the given mux
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/wallets/{wallet_id}/fund", h.fund)
	mux.HandleFunc("POST /v1/wallets/{wallet_id}/payout", h.payout)
}

func (h *Handler) fund(w http.ResponseWriter, r *http.Request) {
	walletID := r.PathValue("wallet_id")

	var req FundRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, errValidation("malformed JSON body"))
		return
	}

	res, err := h.svc.Fund(r.Context(), walletID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (h *Handler) payout(w http.ResponseWriter, r *http.Request) {
	walletID := r.PathValue("wallet_id")

	var req PayoutRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, errValidation("malformed JSON body"))
		return
	}

	res, err := h.svc.Payout(r.Context(), walletID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		writeJSON(w, apiErr.HTTPStatus, apiErr)
		return
	}
	writeJSON(w, http.StatusInternalServerError, &APIError{
		Code:    "internal_error",
		Message: "an unexpected error occurred",
	})
}