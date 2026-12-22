package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"mem/system/2/core/accounts"
	"mem/system/2/core/network"
	"mem/system/2/core/store/postgres"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

type workOS struct {
	issuer, resource string
	verify           auth.TokenVerifier
	cliClient        string
	verifyCLI        auth.TokenVerifier
}

func hostedConfig(ctx context.Context) (*workOS, error) {
	issuer := strings.TrimSuffix(os.Getenv("WORKOS_ISSUER"), "/")
	resource := os.Getenv("MEM_MCP_RESOURCE")
	if issuer == "" && resource == "" {
		return nil, nil
	}
	for _, v := range []string{issuer, resource} {
		u, err := url.Parse(v)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("hosted mode requires WORKOS_ISSUER and MEM_MCP_RESOURCE as absolute HTTPS URLs")
		}
	}
	origin, _ := url.Parse(issuer)
	endpoint, _ := url.Parse(resource)
	if origin.Path != "" || endpoint.Path != "/mcp" {
		return nil, errors.New("use an AuthKit issuer origin and the public /mcp endpoint as the resource")
	}
	keys := oidc.NewRemoteKeySet(ctx, issuer+"/oauth2/jwks")
	verifier := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: resource, SupportedSigningAlgs: []string{oidc.RS256}})
	hosted := &workOS{issuer: issuer, resource: resource, verify: accessTokenVerifier(verifier)}
	if hosted.cliClient = os.Getenv("AYESTAR_CLI_CLIENT_ID"); hosted.cliClient != "" {
		audience := os.Getenv("WORKOS_CLIENT_ID")
		if audience == "" {
			return nil, errors.New("AYESTAR_CLI_CLIENT_ID requires the WorkOS environment WORKOS_CLIENT_ID")
		}
		cli := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.RS256}})
		hosted.verifyCLI = cliTokenVerifier(cli, hosted.cliClient)
	}
	return hosted, nil
}

func accessTokenVerifier(v *oidc.IDTokenVerifier) auth.TokenVerifier {
	return func(ctx context.Context, raw string, _ *http.Request) (*auth.TokenInfo, error) {
		t, err := v.Verify(ctx, raw)
		if err != nil {
			return nil, auth.ErrInvalidToken
		}
		var claims struct {
			Client         string `json:"client_id"`
			Consent        string `json:"sid"`
			Scope          string `json:"scope"`
			SubjectProfile string `json:"sub_profile"`
		}
		if t.Claims(&claims) != nil || t.Subject == "" || claims.Client == "" || claims.Consent == "" || claims.SubjectProfile == "ai_agent" {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{UserID: t.Subject, Expiration: t.Expiry, Scopes: strings.Fields(claims.Scope), Extra: map[string]any{"client": claims.Client}}, nil
	}
}

func cliTokenVerifier(v *oidc.IDTokenVerifier, clientID string) auth.TokenVerifier {
	return func(ctx context.Context, raw string, _ *http.Request) (*auth.TokenInfo, error) {
		t, err := v.Verify(ctx, raw)
		if err != nil {
			return nil, auth.ErrInvalidToken
		}
		var claims struct {
			Client  string `json:"client_id"`
			Consent string `json:"sid"`
			Profile string `json:"sub_profile"`
		}
		if t.Claims(&claims) != nil || t.Subject == "" || claims.Client != clientID || claims.Consent == "" || claims.Profile == "ai_agent" {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{UserID: t.Subject, Expiration: t.Expiry}, nil
	}
}

func inAccountNetwork(db *postgres.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		token := auth.TokenInfoFromContext(r.Context())
		name, ok := selector(out, r)
		if !ok {
			return
		}
		member, err := db.ResolveNetwork(r.Context(), token.UserID, name, r.Header.Get("X-Ayestar-Network-ID"))
		if err != nil {
			accounts.Error(out, err)
			return
		}
		next.ServeHTTP(out, r.WithContext(network.WithAccount(r.Context(), member.Network, member.Account)))
	})
}

func (w *workOS) handler(db *postgres.DB, mcpHandler, captureHandler http.Handler) http.Handler {
	metadata := "/.well-known/oauth-protected-resource"
	scopes := []string{"openid", "offline_access"}
	discovery := auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{Resource: w.resource, ResourceName: "Ayestar", AuthorizationServers: []string{w.issuer}, ScopesSupported: scopes, BearerMethodsSupported: []string{"header"}})
	require := auth.RequireBearerToken(w.verify, &auth.RequireBearerTokenOptions{ResourceMetadataURL: strings.TrimSuffix(w.resource, "/mcp") + metadata + "/mcp", Scopes: []string{"openid"}})
	mux := http.NewServeMux()
	mux.Handle(metadata, discovery)
	mux.Handle(metadata+"/mcp", discovery)
	mux.Handle("/mcp", withGrant(db, mcpHandler, require(inAccountNetwork(db, mcpHandler))))
	if w.cliClient != "" {
		login, _ := json.Marshal(map[string]string{"issuer": w.issuer, "client_id": w.cliClient})
		mux.HandleFunc("GET /.well-known/ayestar-cli", func(out http.ResponseWriter, _ *http.Request) {
			out.Header().Set("Content-Type", "application/json")
			out.Write(login)
		})
		cli := auth.RequireBearerToken(w.verifyCLI, nil)
		mux.Handle("/cli/networks", cli(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
			accounts.Serve(out, r, db, auth.TokenInfoFromContext(r.Context()).UserID)
		})))
		mux.Handle("POST /cli/grant", cli(grantHandler(db)))
		mux.Handle("POST /capture", withGrant(db, captureHandler, cli(inAccountNetwork(db, captureHandler))))
	}
	return mux
}

func selector(w http.ResponseWriter, r *http.Request) (string, bool) {
	for _, key := range []string{"X-Ayestar-Network", "X-Ayestar-Network-ID"} {
		values := r.Header.Values(key)
		if len(values) > 1 || (len(values) == 1 && values[0] == "") {
			http.Error(w, "invalid network selector", 400)
			return "", false
		}
	}
	return r.Header.Get("X-Ayestar-Network"), true
}

func grantHandler(db *postgres.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := auth.TokenInfoFromContext(r.Context())
		name, ok := selector(w, r)
		if !ok {
			return
		}
		member, err := db.ResolveNetwork(r.Context(), token.UserID, name, r.Header.Get("X-Ayestar-Network-ID"))
		if err != nil {
			accounts.Error(w, err)
			return
		}
		expiry := time.Now().Add(10 * time.Minute)
		if token.Expiration.Before(expiry) {
			expiry = token.Expiration
		}
		grant, err := db.IssueGrant(r.Context(), member.ID, expiry)
		if err != nil {
			accounts.Error(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"network": member.Network, "token": grant, "expires_at": expiry.Unix()})
	}
}

func withGrant(db *postgres.DB, next, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer aya_") {
			fallback.ServeHTTP(w, r)
			return
		}
		member, err := db.GrantMembership(r.Context(), bearer)
		if errors.Is(err, postgres.ErrNoGrant) {
			http.Error(w, err.Error(), 401)
			return
		}
		if err != nil {
			http.Error(w, "could not check agent grant", 500)
			return
		}
		if len(r.Header.Values("X-Ayestar-Network-ID")) != 1 || len(r.Header.Values("X-Ayestar-Network")) > 0 || r.Header.Get("X-Ayestar-Network-ID") != member.Network {
			http.Error(w, "network mismatch", 403)
			return
		}
		next.ServeHTTP(w, r.WithContext(network.WithAccount(r.Context(), member.Network, member.Account)))
	})
}

func declareOAuth(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		result, err := next(ctx, method, req)
		list, ok := result.(*mcp.ListToolsResult)
		if err != nil || !ok {
			return result, err
		}
		tools := make([]*mcp.Tool, len(list.Tools))
		for i, t := range list.Tools {
			copy := *t
			copy.Meta = mcp.Meta{"securitySchemes": []any{map[string]any{"type": "oauth2", "scopes": []string{"openid"}}}}
			tools[i] = &copy
		}
		copy := *list
		copy.Tools = tools
		return &copy, nil
	}
}
