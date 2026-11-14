// Package httpapi es el adaptador de entrada: expone los casos de uso como API JSON con Gin.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"github.com/misgastos/backend/internal/core/domain"
	"github.com/misgastos/backend/internal/core/ports"
)

type Services struct {
	Auth       ports.AuthService
	People     ports.PeopleService
	Categories ports.CategoryService
	Accounts   ports.AccountService
	Expenses   ports.ExpenseService
	Debts      ports.DebtService
	Schedule   ports.ScheduleService
	Stats      ports.StatsService
	Backup     ports.BackupService
}

type Server struct {
	svc         Services
	corsOrigins []string
	ping        func(ctx context.Context) error
	debug       bool
}

func NewServer(svc Services, corsOrigins []string, ping func(ctx context.Context) error, debug bool) *Server {
	return &Server{svc: svc, corsOrigins: corsOrigins, ping: ping, debug: debug}
}

func (s *Server) Handler() http.Handler {
	if !s.debug {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(requestLogger(), recoverer(), s.cors())
	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, errorBody{Error: "ruta no encontrada"})
	})
	r.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, errorBody{Error: "método no permitido"})
	})
	s.routes(r)
	return r
}

// ─── Respuestas ────────────────────────────────────────────────────────────

type errorBody struct {
	Error string `json:"error"`
	Field string `json:"field,omitempty"`
}

type idBody struct {
	ID int64 `json:"id"`
}

// handle adapta un handler que devuelve (cuerpo, error) a Gin:
// cuerpo nil → 204, error → código según el tipo de error del dominio.
func handle(h func(c *gin.Context) (any, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		body, err := h(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if body == nil {
			c.Status(http.StatusNoContent)
			return
		}
		c.JSON(http.StatusOK, body)
	}
}

func writeError(c *gin.Context, err error) {
	var ve *domain.ValidationError
	switch {
	case errors.As(err, &ve):
		c.AbortWithStatusJSON(http.StatusBadRequest, errorBody{Error: ve.Message, Field: ve.Field})
	case errors.Is(err, domain.ErrNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, errorBody{Error: err.Error()})
	case errors.Is(err, domain.ErrEmailTaken):
		c.AbortWithStatusJSON(http.StatusConflict, errorBody{Error: err.Error(), Field: "email"})
	case errors.Is(err, domain.ErrInvalidCredentials), errors.Is(err, domain.ErrUnauthorized):
		c.AbortWithStatusJSON(http.StatusUnauthorized, errorBody{Error: err.Error()})
	default:
		slog.Error("error interno", "err", err, "path", c.Request.URL.Path)
		c.AbortWithStatusJSON(http.StatusInternalServerError, errorBody{Error: "error interno del servidor"})
	}
}

// ─── Lectura de la petición ────────────────────────────────────────────────

const maxBody = 1 << 20 // 1 MB; el respaldo usa su propio límite

// bindLimit decodifica el cuerpo JSON en T con un tamaño máximo.
// encoding/json empareja los nombres sin distinguir mayúsculas
// (amountCents → AmountCents, categoryId → CategoryID), así que el cuerpo se
// decodifica directo en los tipos de entrada de los puertos.
func bindLimit[T any](c *gin.Context, limit int64) (T, error) {
	var v T
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	if err := c.ShouldBindJSON(&v); err != nil {
		return v, domain.Invalid("", "cuerpo JSON inválido: "+err.Error())
	}
	return v, nil
}

func bind[T any](c *gin.Context) (T, error) {
	return bindLimit[T](c, maxBody)
}

func pathID(c *gin.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.ErrNotFound
	}
	return id, nil
}

// month lee ?month=YYYY-MM (por defecto, el mes actual del servidor).
func month(c *gin.Context) string {
	return c.DefaultQuery("month", time.Now().Format(domain.MonthLayout))
}

// currency lee ?currency=PEN|USD (vacío = soles; lo valida el servicio).
func currency(c *gin.Context) domain.Currency {
	return domain.Currency(c.Query("currency"))
}

// ─── Middleware ────────────────────────────────────────────────────────────

const userIDKey = "userID"

// requireAuth valida el token Bearer y deja el userID en el contexto de Gin.
func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			writeError(c, domain.ErrUnauthorized)
			return
		}
		userID, err := s.svc.Auth.Authenticate(token)
		if err != nil {
			writeError(c, err)
			return
		}
		c.Set(userIDKey, userID)
		c.Next()
	}
}

// userID es el usuario autenticado (solo en rutas bajo requireAuth).
func userID(c *gin.Context) int64 {
	return c.GetInt64(userIDKey)
}

func (s *Server) cors() gin.HandlerFunc {
	cfg := cors.Config{
		AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Authorization", "Content-Type"},
		MaxAge:       24 * time.Hour,
	}
	if slices.Contains(s.corsOrigins, "*") {
		cfg.AllowAllOrigins = true
	} else {
		cfg.AllowOrigins = s.corsOrigins
	}
	return cors.New(cfg)
}

func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("http",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"ms", time.Since(start).Milliseconds(),
		)
	}
}

func recoverer() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, v any) {
		slog.Error("panic", "value", v, "path", c.Request.URL.Path)
		c.AbortWithStatusJSON(http.StatusInternalServerError, errorBody{Error: "error interno del servidor"})
	})
}
