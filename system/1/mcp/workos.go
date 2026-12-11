package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"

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
		cli := oidc.NewVerifier(issuer, keys, &oidc.Config{SkipClientIDCheck: true, SupportedSigningAlgs: []string{oidc.RS256}})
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
			Client string `json:"client_id"`
		}
		if t.Claims(&claims) != nil || t.Subject == "" || claims.Client != clientID {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{UserID: t.Subject, Expiration: t.Expiry}, nil
	}
}

func inAccountNetwork(db *postgres.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		token := auth.TokenInfoFromContext(r.Context())
		id, err := db.AccountNetwork(r.Context(), token.UserID)
		if err != nil {
			http.Error(out, "account storage unavailable", http.StatusServiceUnavailable)
			return
		}
		next.ServeHTTP(out, r.WithContext(network.With(r.Context(), id)))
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
	mux.Handle("/mcp", require(inAccountNetwork(db, mcpHandler)))
	if w.cliClient != "" {
		login, _ := json.Marshal(map[string]string{"issuer": w.issuer, "client_id": w.cliClient})
		mux.HandleFunc("GET /.well-known/ayestar-cli", func(out http.ResponseWriter, _ *http.Request) {
			out.Header().Set("Content-Type", "application/json")
			out.Write(login)
		})
		mux.Handle("POST /capture", auth.RequireBearerToken(w.verifyCLI, nil)(inAccountNetwork(db, captureHandler)))
	}
	return mux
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
