// Package httpapi provides the Gin HTTP surface for kpapers-api.
package httpapi

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kiberdruzhinnik/kpapers/internal/auth"
	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/pdf"
	"github.com/kiberdruzhinnik/kpapers/internal/services"
)

const maxJSONBodyBytes = 2 << 20

type server struct {
	database  *sql.DB
	runtime   config.AppConfig
	auth      auth.AuthConfig
	processor services.PDFProcessor
}

// NewRouter builds the complete API router. The returned engine does not use
// Gin's default logger, HTML escaping, or slash redirects so its wire behavior
// remains explicit and testable.
func NewRouter(database *sql.DB, runtime config.AppConfig, authentication auth.AuthConfig, processor services.PDFProcessor) *gin.Engine {
	if processor == nil {
		processor = services.NativePDFProcessor{}
	}
	api := &server{database: database, runtime: runtime, auth: authentication, processor: processor}
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.HandleMethodNotAllowed = true
	engine.Use(api.requestLog(), api.recoverPanic())

	engine.NoRoute(func(c *gin.Context) {
		c.Status(http.StatusNotFound)
		c.Writer.WriteHeaderNow()
	})
	engine.NoMethod(func(c *gin.Context) {
		methods := api.allowedMethods(engine, c.Request.URL.Path)
		if len(methods) != 0 {
			c.Header("Allow", strings.Join(methods, ","))
		}
		c.Status(http.StatusMethodNotAllowed)
		c.Writer.WriteHeaderNow()
	})

	engine.GET("/healthz", api.health)
	engine.HEAD("/healthz", api.health)
	engine.POST("/api/login", api.login)
	engine.POST("/api/management/login", api.login)
	engine.GET("/feeds/:feed_id", api.renderRSS)
	engine.HEAD("/feeds/:feed_id", api.renderRSS)
	engine.GET("/documents/:document_id/download", api.publicDownload)
	engine.HEAD("/documents/:document_id/download", api.publicDownload)

	management := engine.Group("/api/management", api.requireSession())
	management.GET("/session", api.session)
	management.HEAD("/session", api.session)
	management.DELETE("/session", api.logout)
	management.GET("/overview", api.overview)
	management.HEAD("/overview", api.overview)
	management.GET("/searches", api.listSearches)
	management.HEAD("/searches", api.listSearches)
	management.POST("/searches", api.createSearch)
	management.PUT("/searches/:id", api.updateSearch)
	management.DELETE("/searches/:id", api.deleteSearch)
	management.GET("/searches/:id/results", api.searchResults)
	management.HEAD("/searches/:id/results", api.searchResults)
	management.PUT("/searches/:id/months/:month/manual-url", api.setManualURL)
	management.DELETE("/searches/:id/months/:month/manual-url", api.deleteManualURL)
	management.POST("/searches/:id/discover", api.discoverSearch)
	management.GET("/settings/forum-discovery", api.getForumSettings)
	management.HEAD("/settings/forum-discovery", api.getForumSettings)
	management.PUT("/settings/forum-discovery", api.setForumSettings)
	management.GET("/settings/proxy", api.getGlobalProxy)
	management.HEAD("/settings/proxy", api.getGlobalProxy)
	management.PUT("/settings/proxy", api.setGlobalProxy)
	management.DELETE("/settings/proxy", api.clearGlobalProxy)
	management.GET("/feeds/:feed_id/proxy", api.getFeedProxy)
	management.HEAD("/feeds/:feed_id/proxy", api.getFeedProxy)
	management.PUT("/feeds/:feed_id/proxy", api.setFeedProxy)
	management.GET("/review-queue", api.reviewQueue)
	management.HEAD("/review-queue", api.reviewQueue)
	management.GET("/feeds", api.listFeeds)
	management.HEAD("/feeds", api.listFeeds)
	management.POST("/feeds", api.createFeed)
	management.PUT("/feeds/:feed_id", api.updateFeed)
	management.DELETE("/feeds/:feed_id", api.deactivateFeed)
	management.POST("/feeds/:feed_id/archive", api.archiveFeed)
	management.POST("/feeds/:feed_id/restore", api.restoreFeed)
	management.DELETE("/feeds/:feed_id/permanent", api.deleteFeed)
	management.POST("/feeds/:feed_id/refresh", api.forceFeedRefresh)
	management.GET("/feeds/:feed_id/export", api.exportFeed)
	management.HEAD("/feeds/:feed_id/export", api.exportFeed)
	management.GET("/feeds/:feed_id/years", api.listYears)
	management.HEAD("/feeds/:feed_id/years", api.listYears)
	management.POST("/feeds/:feed_id/years", api.createYear)
	management.DELETE("/feeds/:feed_id/years/:year", api.deleteYear)
	management.POST("/feeds/:feed_id/years/:year/archive", api.archiveYear)
	management.POST("/feeds/:feed_id/years/:year/restore", api.restoreYear)
	management.POST("/feeds/:feed_id/years/:year/refresh", api.forceYearRefresh)
	management.GET("/feeds/:feed_id/years/:year/export", api.exportYear)
	management.HEAD("/feeds/:feed_id/years/:year/export", api.exportYear)
	management.GET("/feeds/:feed_id/years/:year/months", api.listMonths)
	management.HEAD("/feeds/:feed_id/years/:year/months", api.listMonths)
	management.PUT("/feeds/:feed_id/years/:year/months/:month", api.createMonth)
	management.GET("/months/:month_id/documents", api.listDocuments)
	management.HEAD("/months/:month_id/documents", api.listDocuments)
	management.GET("/months/:month_id/export", api.exportMonth)
	management.HEAD("/months/:month_id/export", api.exportMonth)
	management.DELETE("/months/:month_id", api.deleteMonth)
	management.POST("/months/:month_id/archive", api.archiveMonth)
	management.POST("/months/:month_id/restore", api.restoreMonth)
	management.POST("/months/:month_id/discover", api.discoverMonth)
	management.POST("/months/:month_id/refresh", api.forceMonthRefresh)
	management.PUT("/documents/:document_id/promotion", api.setPromotion)
	management.POST("/documents/:document_id/extract", api.extractDocument)
	management.GET("/documents/:document_id/source", api.reviewDownload)
	management.HEAD("/documents/:document_id/source", api.reviewDownload)
	return engine
}

func (s *server) health(c *gin.Context) {
	writeJSON(c, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) session(c *gin.Context) {
	writeJSON(c, http.StatusOK, map[string]string{"status": "authenticated"})
}

func (s *server) login(c *gin.Context) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !bindJSON(c, &input) {
		return
	}
	if !s.auth.UsernameMatches(input.Username) || !s.auth.VerifyPassword(input.Password) {
		c.Status(http.StatusUnauthorized)
		return
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	token := s.auth.CreateSessionToken(uint64(time.Now().Unix())+auth.SessionSeconds, nonce)
	c.Header("Set-Cookie", s.auth.LoginCookie(token))
	writeJSON(c, http.StatusOK, map[string]bool{"authenticated": true})
}

func (s *server) logout(c *gin.Context) {
	c.Header("Set-Cookie", auth.LogoutCookie())
	c.Status(http.StatusNoContent)
}

func (s *server) requireSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !s.auth.ValidSessionCookie(c.GetHeader("Cookie"), uint64(time.Now().Unix())) {
			c.Status(http.StatusUnauthorized)
			c.Abort()
			return
		}
		c.Next()
	}
}

func (s *server) renderRSS(c *gin.Context) {
	xml, err := services.RenderRSS(c.Request.Context(), s.database, c.Param("feed_id"), s.runtime.PublicBaseURL, time.Now(), pdfFormatter{})
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/rss+xml; charset=utf-8", []byte(xml))
}

func (s *server) publicDownload(c *gin.Context) { s.download(c, true) }
func (s *server) reviewDownload(c *gin.Context) { s.download(c, false) }

func (s *server) download(c *gin.Context, publicOnly bool) {
	target, err := services.DownloadTarget(c.Request.Context(), s.database, c.Param("document_id"), publicOnly, s.runtime)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.Header("Location", target.String())
	c.Status(http.StatusTemporaryRedirect)
}

type pdfFormatter struct{}

func (pdfFormatter) FilenameDisplayTitle(filename string) string {
	return pdf.FilenameDisplayTitle(filename)
}
func (pdfFormatter) NormalizeArticleHeadingHTML(html, filename string) string {
	return pdf.NormalizeArticleHeadingHTML(html, filename)
}
func (pdfFormatter) HTMLToMarkdown(html string) string { return pdf.HTMLToMarkdown(html) }

func writeJSON(c *gin.Context, status int, value any) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	body := bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))
	c.Data(status, "application/json", body)
}

func bindJSON(c *gin.Context, destination any) bool {
	if c.Request.Body == nil {
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.String(http.StatusBadRequest, "Failed to parse the request body as JSON: EOF")
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONBodyBytes)
	decoder := json.NewDecoder(c.Request.Body)
	if err := decoder.Decode(destination); err != nil {
		if errors.Is(err, io.EOF) {
			c.Header("Content-Type", "text/plain; charset=utf-8")
			c.String(http.StatusBadRequest, "Failed to parse the request body as JSON: EOF")
			return false
		}
		if strings.Contains(err.Error(), "request body too large") {
			c.Header("Content-Type", "text/plain; charset=utf-8")
			c.String(http.StatusRequestEntityTooLarge, "Failed to buffer the request body: length limit exceeded")
			return false
		}
		message := "Failed to parse the request body as JSON: " + err.Error()
		if strings.HasPrefix(strings.TrimSpace(err.Error()), "invalid character") {
			message = "Failed to parse the request body as JSON: key must be a string at line 1 column 2"
		}
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.String(http.StatusBadRequest, message)
		return false
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.String(http.StatusBadRequest, "Failed to parse the request body as JSON: trailing characters")
		return false
	}
	return true
}

func (s *server) requestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		slog.Info("request completed", "event", "http_request", "method", c.Request.Method,
			"path", c.Request.URL.Path, "status", c.Writer.Status(), "duration_ms", uint64(time.Since(started).Milliseconds()))
	}
}

func (s *server) recoverPanic() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		slog.Error("request panicked", "event", "http_request_panicked", "path", c.Request.URL.Path, "error", fmt.Sprint(recovered))
		writeJSON(c, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
		c.Abort()
	})
}

func (s *server) allowedMethods(engine *gin.Engine, requestPath string) []string {
	seen := make(map[string]bool)
	for _, route := range engine.Routes() {
		if routePathMatches(route.Path, requestPath) {
			seen[route.Method] = true
		}
	}
	order := []string{"GET", "HEAD", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"}
	methods := make([]string, 0, len(seen))
	for _, method := range order {
		if seen[method] {
			methods = append(methods, method)
		}
	}
	return methods
}

func routePathMatches(pattern, requestPath string) bool {
	patternParts := strings.Split(strings.Trim(pattern, "/"), "/")
	pathParts := strings.Split(strings.Trim(requestPath, "/"), "/")
	if len(patternParts) != len(pathParts) {
		return false
	}
	for index, part := range patternParts {
		if strings.HasPrefix(part, "*") {
			return index < len(pathParts)
		}
		if strings.HasPrefix(part, ":") {
			if pathParts[index] == "" {
				return false
			}
			continue
		}
		if part != pathParts[index] {
			return false
		}
	}
	return true
}

func parseIntegerPath(c *gin.Context, key string, index int) (int64, bool) {
	value := c.Param(key)
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err == nil {
		return parsed, true
	}
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.String(http.StatusBadRequest, fmt.Sprintf("Invalid URL: Cannot parse value at index %d with value `%s` to a `i64`", index, value))
	return 0, false
}

func parseBoolQuery(c *gin.Context, key string) (bool, bool) {
	value, exists := c.GetQuery(key)
	if !exists {
		return false, true
	}
	if value == "true" {
		return true, true
	}
	if value == "false" {
		return false, true
	}
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.String(http.StatusBadRequest, fmt.Sprintf("Failed to deserialize query string: %s: provided string was not `true` or `false`", key))
	return false, false
}

func writeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrInvalidInput):
		c.Status(http.StatusBadRequest)
	case errors.Is(err, services.ErrNotFound):
		c.Status(http.StatusNotFound)
	case errors.Is(err, services.ErrConflict):
		c.Status(http.StatusConflict)
	case errors.Is(err, services.ErrUpstream):
		c.Status(http.StatusBadGateway)
	default:
		c.Status(http.StatusInternalServerError)
	}
}
