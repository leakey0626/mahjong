// Package handler 实现 HTTP 接口层。
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"mahjong/src/domain/value"
	"mahjong/src/kit/log"
	"mahjong/src/kit/ratelimit"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
	"mahjong/src/service/auth"
	"mahjong/src/service/login"
	"mahjong/src/service/table"
)

const (
	maxBodyBytes             = 1 << 20
	defaultLoginIPLimit      = 60
	defaultLoginAccountLimit = 10
	defaultRegisterIPLimit   = 20
	limitWindow              = time.Minute
	healthCheckTimeout       = 2 * time.Second
)

// Deps 是 HTTP 接口层的外部依赖。
type Deps struct {
	Sessions          *auth.Store
	Login             *login.Service
	Tables            table.Service
	Health            func(ctx context.Context) error
	TrustProxy        bool
	Now               func() int64
	LoginIPLimit      int
	LoginAccountLimit int
	RegisterIPLimit   int
}

type authInfo struct {
	userId int64
	token  string
}

type authContextKey struct{}

// Handler 实现注册、登录、牌桌与命令接口。
type Handler struct {
	sessions            *auth.Store
	login               *login.Service
	tables              table.Service
	health              func(ctx context.Context) error
	trustProxy          bool
	now                 func() int64
	loginIPLimiter      *ratelimit.Limiter
	loginAccountLimiter *ratelimit.Limiter
	registerIPLimiter   *ratelimit.Limiter
}

// New 构造 HTTP 接口处理器。
func New(deps Deps) *Handler {
	now := deps.Now
	if now == nil {
		now = func() int64 { return time.Now().Unix() }
	}
	return &Handler{
		sessions:            deps.Sessions,
		login:               deps.Login,
		tables:              deps.Tables,
		health:              deps.Health,
		trustProxy:          deps.TrustProxy,
		now:                 now,
		loginIPLimiter:      ratelimit.New(limitWindow, positiveOr(deps.LoginIPLimit, defaultLoginIPLimit)),
		loginAccountLimiter: ratelimit.New(limitWindow, positiveOr(deps.LoginAccountLimit, defaultLoginAccountLimit)),
		registerIPLimiter:   ratelimit.New(limitWindow, positiveOr(deps.RegisterIPLimit, defaultRegisterIPLimit)),
	}
}

// Auth 校验 Bearer token 并把玩家身份注入请求上下文。
func (h *Handler) Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := requestToken(r)
		if token == "" || h.sessions == nil {
			h.writeError(w, r, status_code.Unauthorized.ToError("missing session token"))
			return
		}
		userId, ok := h.sessions.Validate(token)
		if !ok {
			h.writeError(w, r, status_code.Unauthorized.ToError("invalid session token"))
			return
		}
		ctx := context.WithValue(r.Context(), authContextKey{}, authInfo{userId: userId, token: token})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func authFrom(ctx context.Context) (authInfo, bool) {
	info, ok := ctx.Value(authContextKey{}).(authInfo)
	return info, ok
}

func (h *Handler) writeSuccess(w http.ResponseWriter, r *http.Request, data any) {
	h.writeResult(w, r, data, nil)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err value.Error) {
	h.writeResult(w, r, nil, err)
}

func (h *Handler) writeResult(w http.ResponseWriter, r *http.Request, data any, err value.Error) {
	resp := httpapi.BaseResp{Code: int64(status_code.Success), Message: status_code.Success.Message(), Data: data, ServerTime: h.now()}
	status := http.StatusOK
	if err != nil {
		resp.Code = int64(err.Code())
		resp.Message = err.Message()
		status = statusForCode(err.Code())
		if err.Code() == status_code.InternalError {
			log.CtxErrorFmt(r.Context(), "http %s %s: %v", r.Method, r.URL.Path, err)
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if encodeErr := json.NewEncoder(w).Encode(resp); encodeErr != nil {
		log.CtxErrorFmt(r.Context(), "encode http response: %v", encodeErr)
	}
}

func statusForCode(code status_code.Code) int {
	switch code {
	case status_code.Unauthorized:
		return http.StatusUnauthorized
	case status_code.TooManyRequests:
		return http.StatusTooManyRequests
	case status_code.InternalError:
		return http.StatusInternalServerError
	default:
		return http.StatusOK
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) value.Error {
	if r.Body == nil {
		if allowEmpty {
			return nil
		}
		return status_code.ParamInvalid.ToError("missing request body")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		if allowEmpty && errors.Is(err, io.EOF) {
			return nil
		}
		return status_code.ParamInvalid.ToError("invalid request body")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return status_code.ParamInvalid.ToError("request body must contain a single json value")
	}
	return nil
}

func requestToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(header) > len("Bearer ") && strings.EqualFold(header[:len("Bearer ")], "Bearer ") {
		return strings.TrimSpace(header[len("Bearer "):])
	}
	return strings.TrimSpace(r.Header.Get("X-Token"))
}

func (h *Handler) clientIP(r *http.Request) string {
	if h.trustProxy {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			first := strings.TrimSpace(strings.Split(forwarded, ",")[0])
			if first != "" {
				return first
			}
		}
		if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
			return realIP
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func positiveOr(limit int, fallback int) int {
	if limit > 0 {
		return limit
	}
	return fallback
}
