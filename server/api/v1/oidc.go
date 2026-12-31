package v1

import (
	"errors"
	"net/http"
	"strings"

	"flec_blog/internal/model"
	"flec_blog/internal/service"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type OIDCController struct{ Provider *service.OIDCProvider }

func (c *OIDCController) Enabled(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	issuer, err := c.Provider.Issuer(ctx.Request.Context())
	if err != nil {
		ctx.AbortWithStatusJSON(500, gin.H{"error": "server_error"})
		return
	}
	if issuer == "" {
		ctx.AbortWithStatus(http.StatusNotFound)
		return
	}
	ctx.Set("issuer", issuer)
}

func (c *OIDCController) Discovery(ctx *gin.Context) {
	issuer := ctx.GetString("issuer")
	ctx.JSON(200, gin.H{
		"issuer": issuer, "authorization_endpoint": issuer + "/oidc/authorize",
		"token_endpoint": issuer + "/oidc/token", "userinfo_endpoint": issuer + "/oidc/userinfo",
		"jwks_uri": issuer + "/oidc/jwks", "response_types_supported": []string{"code"},
		"response_modes_supported": []string{"query"}, "grant_types_supported": []string{"authorization_code"},
		"subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post", "none"},
		"scopes_supported":                      []string{"openid", "profile", "email"},
		"claims_supported":                      []string{"iss", "sub", "aud", "exp", "iat", "nonce", "name", "preferred_username", "picture", "email", "email_verified"},
		"request_uri_parameter_supported":       false,
	})
}

func (c *OIDCController) Keys(ctx *gin.Context) {
	keys, err := c.Provider.JWKS(ctx.Request.Context())
	if err != nil {
		ctx.JSON(500, gin.H{"error": "server_error"})
		return
	}
	ctx.JSON(200, keys)
}

func (c *OIDCController) Request(ctx *gin.Context) {
	var request service.OIDCRequest
	if ctx.ShouldBindJSON(&request) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	client, err := c.Provider.ValidateRequest(ctx.Request.Context(), request)
	if err != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	if request.Prompt == "none" {
		target, err := c.Provider.Authorize(ctx.Request.Context(), ctx.GetString("issuer"), request, nil, false)
		if err != nil {
			response.Error(ctx, err)
			return
		}
		response.Success(ctx, gin.H{"redirect": target})
		return
	}
	response.Success(ctx, gin.H{"name": client.Name, "redirect_uri": client.RedirectURI, "scope": strings.Fields(request.Scope)})
}

func (c *OIDCController) Authorize(ctx *gin.Context) {
	var input struct {
		Request service.OIDCRequest `json:"request"`
		Allow   *bool               `json:"allow" binding:"required"`
	}
	if !strings.HasPrefix(ctx.GetHeader("Authorization"), "Bearer ") || ctx.ShouldBindJSON(&input) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	user := ctx.MustGet("user").(*model.User)
	target, err := c.Provider.Authorize(ctx.Request.Context(), ctx.GetString("issuer"), input.Request, user, *input.Allow)
	if err != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	response.Success(ctx, gin.H{"redirect": target})
}

func (c *OIDCController) Token(ctx *gin.Context) {
	ctx.Header("Pragma", "no-cache")
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 16<<10)
	if ctx.ContentType() != "application/x-www-form-urlencoded" || ctx.Request.ParseForm() != nil {
		ctx.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	form := ctx.Request.PostForm
	for _, values := range form {
		if len(values) > 1 {
			ctx.JSON(400, gin.H{"error": "invalid_request"})
			return
		}
	}
	if form.Get("grant_type") != "authorization_code" {
		ctx.JSON(400, gin.H{"error": "unsupported_grant_type"})
		return
	}
	id, secret, basic := ctx.Request.BasicAuth()
	if basic && (form.Has("client_secret") || (form.Has("client_id") && form.Get("client_id") != id)) {
		ctx.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	if !basic {
		id, secret = form.Get("client_id"), form.Get("client_secret")
	}
	tokens, err := c.Provider.Exchange(ctx.Request.Context(), ctx.GetString("issuer"), id, secret, form)
	switch {
	case errors.Is(err, service.ErrOIDCClient):
		ctx.Header("WWW-Authenticate", `Basic realm="oidc"`)
		ctx.JSON(401, gin.H{"error": "invalid_client"})
	case errors.Is(err, service.ErrOIDCGrant):
		ctx.JSON(400, gin.H{"error": "invalid_grant"})
	case err != nil:
		ctx.JSON(500, gin.H{"error": "server_error"})
	default:
		ctx.JSON(200, tokens)
	}
}

func (c *OIDCController) UserInfo(ctx *gin.Context) {
	token, ok := strings.CutPrefix(ctx.GetHeader("Authorization"), "Bearer ")
	if !ok {
		token = ""
	}
	info, err := c.Provider.UserInfo(ctx.Request.Context(), ctx.GetString("issuer"), token)
	if err != nil {
		ctx.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
		ctx.JSON(401, gin.H{"error": "invalid_token"})
		return
	}
	ctx.JSON(200, info)
}

func (c *OIDCController) ListClients(ctx *gin.Context) {
	clients, err := c.Provider.Clients(ctx.Request.Context())
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, clients)
}

func (c *OIDCController) SaveClient(ctx *gin.Context) {
	var input struct {
		Name        string `json:"name" binding:"required,max=100"`
		RedirectURI string `json:"redirect_uri" binding:"required,max=2048"`
		IsPublic    bool   `json:"is_public"`
	}
	if ctx.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Name) == "" {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	client := service.OIDCClient{
		ClientID: ctx.Param("id"), Name: input.Name, RedirectURI: input.RedirectURI, IsPublic: input.IsPublic,
	}
	secret, err := c.Provider.SaveClient(ctx.Request.Context(), &client)
	if errors.Is(err, service.ErrOIDCClient) {
		response.Error(ctx, errcode.InvalidParams.WithKey("oidc.invalidRedirect").WithMsg("请填写有效的 HTTPS 回调地址"))
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Error(ctx, errcode.NotFound)
		return
	}
	if err != nil {
		response.Error(ctx, err)
		return
	}
	if ctx.Param("id") != "" {
		response.Success(ctx, nil)
		return
	}
	credentials := gin.H{"client_id": client.ClientID}
	if secret != "" {
		credentials["client_secret"] = secret
	}
	ctx.Header("Cache-Control", "no-store")
	response.Created(ctx, credentials)
}

func (c *OIDCController) RotateClientSecret(ctx *gin.Context) {
	id := ctx.Param("id")
	secret, err := c.Provider.RotateClientSecret(ctx.Request.Context(), id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Error(ctx, errcode.NotFound)
		return
	}
	if err != nil {
		response.Error(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	response.Success(ctx, gin.H{"client_id": id, "client_secret": secret})
}

func (c *OIDCController) DeleteClient(ctx *gin.Context) {
	if err := c.Provider.RevokeClient(ctx.Request.Context(), ctx.Param("id")); err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, nil)
}
