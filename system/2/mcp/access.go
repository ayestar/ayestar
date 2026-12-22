package main

import (
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"mem/system/2/core/accounts"
	"mem/system/2/core/network"
	"mem/system/2/core/store/postgres"
)

// wrap a handler with auth
// reads the bearer token and compares to secret
func scopedAccess(secret []byte, db *postgres.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		hasSecret := subtle.ConstantTimeCompare([]byte(bearer), secret) == 1
		if r.URL.Path == "/accounts/networks" || r.URL.Path == "/accounts/members" || (r.Method == http.MethodGet && r.URL.Path == "/accounts/token") {
			subject := r.URL.Query().Get("subject")
			if !hasSecret || subject == "" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if r.URL.Path != "/accounts/token" {
				accounts.Serve(w, r, db, subject)
				return
			}
			member, err := db.ResolveNetwork(r.Context(), subject, "", r.URL.Query().Get("id"))
			if err != nil {
				accounts.Error(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"network": member.Network, "name": member.Name, "token": network.IssueMember(secret, member.ID, time.Hour)})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/networks" {
			if !hasSecret {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			networks, err := db.Networks(r.Context())
			if err != nil {
				log.Printf("list networks: %v", err)
				http.Error(w, "could not list networks", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(networks)
			return
		}
		var id string
		var err error
		if strings.HasPrefix(bearer, "member:") {
			var membership int64
			membership, err = network.VerifyMember(secret, bearer)
			if err == nil {
				id, err = db.MembershipNetwork(r.Context(), membership)
			}
		} else {
			id, err = network.Verify(secret, bearer)
		}
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(network.With(r.Context(), id)))
	})
}
