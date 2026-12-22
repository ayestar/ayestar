package accounts

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"mem/system/2/core/store/postgres"
)

func Serve(w http.ResponseWriter, r *http.Request, db *postgres.DB, subject string) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case "POST":
		var change postgres.NetworkChange
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&change) != nil || d.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid network change", 400)
			return
		}
		if err := db.ChangeNetwork(r.Context(), subject, change); err != nil {
			Error(w, err)
			return
		}
		w.WriteHeader(204)
	case "GET":
		nets, err := db.AvailableNetworks(r.Context(), subject)
		if err != nil {
			Error(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(nets)
	default:
		w.WriteHeader(405)
	}
}

func Error(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, postgres.ErrNotOwner):
		http.Error(w, err.Error(), 403)
	case errors.Is(err, postgres.ErrNoNetwork):
		http.Error(w, err.Error(), 404)
	case errors.Is(err, postgres.ErrDefaultInUse), errors.Is(err, postgres.ErrNetworkConflict), errors.Is(err, postgres.ErrDefaultNetwork):
		http.Error(w, err.Error(), 409)
	case errors.Is(err, postgres.ErrNetworkChange), errors.Is(err, postgres.ErrNetworkName):
		http.Error(w, err.Error(), 400)
	default:
		http.Error(w, "account storage unavailable", 503)
	}
}
