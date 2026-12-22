package accounts

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"mem/system/2/core/store/postgres"
)

func decodeChange(w http.ResponseWriter, r *http.Request, change any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(change) != nil || d.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid network change", 400)
		return false
	}
	return true
}

func Serve(w http.ResponseWriter, r *http.Request, db *postgres.DB, subject string) {
	w.Header().Set("Cache-Control", "no-store")
	members := r.URL.Path == "/accounts/members"
	id := r.URL.Query().Get("id")
	var err error
	switch r.Method {
	case "POST":
		if members {
			var member postgres.MemberChange
			if !decodeChange(w, r, &member) {
				return
			}
			err = db.ChangeMember(r.Context(), subject, id, member)
		} else {
			var change postgres.NetworkChange
			if !decodeChange(w, r, &change) {
				return
			}
			err = db.ChangeNetwork(r.Context(), subject, change)
		}
		if err != nil {
			Error(w, err)
			return
		}
		w.WriteHeader(204)
	case "GET":
		var result any
		if members {
			result, err = db.Members(r.Context(), subject, id)
		} else {
			result, err = db.AvailableNetworks(r.Context(), subject)
		}
		if err != nil {
			Error(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	default:
		w.WriteHeader(405)
	}
}

func Error(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, postgres.ErrNotOwner):
		http.Error(w, err.Error(), 403)
	case errors.Is(err, postgres.ErrNoNetwork), errors.Is(err, postgres.ErrNoAccount):
		http.Error(w, err.Error(), 404)
	case errors.Is(err, postgres.ErrDefaultInUse), errors.Is(err, postgres.ErrNetworkConflict),
		errors.Is(err, postgres.ErrDefaultNetwork), errors.Is(err, postgres.ErrAlreadyMember):
		http.Error(w, err.Error(), 409)
	case errors.Is(err, postgres.ErrNetworkChange), errors.Is(err, postgres.ErrNetworkName):
		http.Error(w, err.Error(), 400)
	default:
		http.Error(w, "account storage unavailable", 503)
	}
}
