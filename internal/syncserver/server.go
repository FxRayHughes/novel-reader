package syncserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Server 聚合同步 API、PostgreSQL 连接与账户隔离的书籍文件目录。
type Server struct {
	config Config
	db     *gorm.DB
	logger *slog.Logger
	mux    *http.ServeMux
}

// New 创建同步服务并执行数据库迁移；数据库不可用时直接返回错误，避免启动半可用实例。
func New(config Config, logger *slog.Logger) (*Server, error) {
	database, err := openDatabase(config)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(config.BookStoragePath, 0o750); err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	server := &Server{config: config, db: database, logger: logger, mux: http.NewServeMux()}
	server.registerRoutes()
	return server, nil
}

// Handler 返回包含恢复、安全响应头与 CORS 的完整 HTTP 处理器。
func (s *Server) Handler() http.Handler {
	return s.recoverMiddleware(s.corsMiddleware(s.securityHeadersMiddleware(s.mux)))
}

// Close 关闭 PostgreSQL 连接池，供进程优雅退出与测试清理使用。
func (s *Server) Close() error {
	sqlDatabase, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDatabase.Close()
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /v1/config/public", s.handlePublicConfig)
	s.mux.HandleFunc("POST /v1/auth/register", s.handleRegister)
	s.mux.Handle("GET /v1/me", s.requireAccount(http.HandlerFunc(s.handleMe)))
	s.mux.Handle("GET /v1/admin/config", s.requireAdmin(http.HandlerFunc(s.handleGetAdminConfig)))
	s.mux.Handle("PUT /v1/admin/config", s.requireAdmin(http.HandlerFunc(s.handleUpdateAdminConfig)))
	s.mux.Handle("GET /v1/admin/users", s.requireAdmin(http.HandlerFunc(s.handleListAdminUsers)))
	s.mux.Handle("POST /v1/admin/users", s.requireAdmin(http.HandlerFunc(s.handleCreateAdminUser)))
	s.mux.Handle("PATCH /v1/admin/users/{userID}", s.requireAdmin(http.HandlerFunc(s.handleUpdateAdminUser)))
	s.mux.Handle("POST /v1/admin/users/{userID}/keys", s.requireAdmin(http.HandlerFunc(s.handleCreateAdminKey)))
	s.mux.Handle("DELETE /v1/admin/users/{userID}/keys/{keyID}", s.requireAdmin(http.HandlerFunc(s.handleRevokeAdminKey)))
	s.mux.Handle("GET /v1/sync", s.requireAccount(http.HandlerFunc(s.handlePullSync)))
	s.mux.Handle("PUT /v1/sync", s.requireAccount(http.HandlerFunc(s.handlePushSync)))
	s.mux.Handle("POST /v1/books", s.requireAccount(http.HandlerFunc(s.handleUploadBook)))
	s.mux.Handle("GET /v1/books/{bookKey}/chapters", s.requireAccount(http.HandlerFunc(s.handleListChapters)))
	s.mux.Handle("GET /v1/books/{bookKey}/chapters/{chapterIndex}", s.requireAccount(http.HandlerFunc(s.handleGetChapter)))
	s.mux.Handle("GET /v1/books/{bookKey}/content", s.requireAccount(http.HandlerFunc(s.handleDownloadBook)))
	s.mux.Handle("DELETE /v1/books/{bookKey}", s.requireAccount(http.HandlerFunc(s.handleDeleteBook)))
	s.mux.Handle("GET /v1/catalog/books", s.requireAccount(http.HandlerFunc(s.handleListCatalog)))
	s.mux.Handle("GET /v1/catalog/categories", s.requireAccount(http.HandlerFunc(s.handleListCatalogCategories)))
	s.mux.Handle("POST /v1/catalog/books/{ownerID}/{bookKey}/add", s.requireAccount(http.HandlerFunc(s.handleAddCatalogBook)))
}

func (s *Server) handleHealth(response http.ResponseWriter, request *http.Request) {
	if err := s.db.WithContext(request.Context()).Exec("SELECT 1").Error; err != nil {
		writeError(response, http.StatusServiceUnavailable, "database_unavailable", "database is unavailable")
		return
	}
	writeJSON(response, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("request panic", "error", recovered, "method", request.Method, "path", request.URL.Path)
				writeError(response, http.StatusInternalServerError, "internal_error", "internal server error")
			}
		}()
		next.ServeHTTP(response, request)
	})
}

func (s *Server) securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("X-Content-Type-Options", "nosniff")
		response.Header().Set("X-Frame-Options", "DENY")
		response.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(response, request)
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(s.config.AllowedOrigins))
	for _, origin := range s.config.AllowedOrigins {
		allowed[origin] = struct{}{}
	}
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		origin := request.Header.Get("Origin")
		if _, ok := allowed[origin]; origin != "" && ok {
			response.Header().Set("Access-Control-Allow-Origin", origin)
			response.Header().Set("Vary", "Origin")
			response.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			response.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if request.Method == http.MethodOptions {
			response.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(response, request)
	})
}

func decodeJSON(response http.ResponseWriter, request *http.Request, target any) error {
	request.Body = http.MaxBytesReader(response, request.Body, 2<<20)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.Decode(&struct{}{}) == nil {
		return errors.New("request body must contain one JSON value")
	}
	return nil
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(value)
}

func writeError(response http.ResponseWriter, status int, code string, message string) {
	writeJSON(response, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

type contextKey string

const accountContextKey contextKey = "sync-account"

type authenticatedAccount struct {
	UserID  string
	KeyID   string
	IsAdmin bool
}

func accountFromContext(ctx context.Context) authenticatedAccount {
	account, _ := ctx.Value(accountContextKey).(authenticatedAccount)
	return account
}

func bearerToken(header string) string {
	prefix, token, found := strings.Cut(strings.TrimSpace(header), " ")
	if !found || !strings.EqualFold(prefix, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

func unixMilliNow() int64 {
	return time.Now().UnixMilli()
}
