package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kiberdruzhinnik/kpapers/internal/domain"
	"github.com/kiberdruzhinnik/kpapers/internal/export"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/documents"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/feeds"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/forum_searches"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/months"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/overview"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/review_queue"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/settings"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/years"
	"github.com/kiberdruzhinnik/kpapers/internal/services"
)

func (s *server) overview(c *gin.Context) {
	value, err := overview.GetSummary(c.Request.Context(), s.database)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) reviewQueue(c *gin.Context) {
	archived, ok := parseBoolQuery(c, "archived")
	if !ok {
		return
	}
	value, err := review_queue.List(c.Request.Context(), s.database, archived)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) listDocuments(c *gin.Context) {
	value, err := documents.ListByMonth(c.Request.Context(), s.database, c.Param("month_id"))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) setPromotion(c *gin.Context) {
	var input struct {
		OverrideValue *string `json:"override_value"`
	}
	if !bindJSON(c, &input) {
		return
	}
	if err := services.SetPromotionOverride(c.Request.Context(), s.database, c.Param("document_id"), input.OverrideValue); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *server) extractDocument(c *gin.Context) {
	force, ok := parseBoolQuery(c, "force")
	if !ok {
		return
	}
	value, err := services.ExtractDocument(c.Request.Context(), s.database, c.Param("document_id"), force, s.runtime, s.processor)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) listFeeds(c *gin.Context) {
	value, err := feeds.List(c.Request.Context(), s.database)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) createFeed(c *gin.Context) {
	var input services.FeedInput
	if !bindJSON(c, &input) {
		return
	}
	value, err := services.CreateFeed(c.Request.Context(), s.database, input)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeJSON(c, http.StatusCreated, value)
}

func (s *server) updateFeed(c *gin.Context) {
	var input services.FeedInput
	if !bindJSON(c, &input) {
		return
	}
	value, err := services.UpdateFeed(c.Request.Context(), s.database, c.Param("feed_id"), input)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) deactivateFeed(c *gin.Context) {
	updated, err := feeds.Deactivate(c.Request.Context(), s.database, c.Param("feed_id"))
	writeChangedStatus(c, updated, err)
}

func (s *server) archiveFeed(c *gin.Context) { s.setFeedActive(c, false) }
func (s *server) restoreFeed(c *gin.Context) { s.setFeedActive(c, true) }

func (s *server) setFeedActive(c *gin.Context, active bool) {
	updated, err := feeds.SetActive(c.Request.Context(), s.database, c.Param("feed_id"), active)
	writeChangedStatus(c, updated, err)
}

func (s *server) deleteFeed(c *gin.Context) {
	updated, err := feeds.Delete(c.Request.Context(), s.database, c.Param("feed_id"))
	writeChangedStatus(c, updated, err)
}

func writeChangedStatus(c *gin.Context, updated bool, err error) {
	if err != nil {
		c.Status(http.StatusInternalServerError)
	} else if !updated {
		c.Status(http.StatusNotFound)
	} else {
		c.Status(http.StatusNoContent)
	}
}

func (s *server) listYears(c *gin.Context) {
	value, err := years.List(c.Request.Context(), s.database, c.Param("feed_id"))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) createYear(c *gin.Context) {
	var input struct {
		Year int64 `json:"year"`
	}
	if !bindJSON(c, &input) {
		return
	}
	value, err := services.CreateYear(c.Request.Context(), s.database, c.Param("feed_id"), input.Year)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeJSON(c, http.StatusCreated, value)
}

func (s *server) deleteYear(c *gin.Context) {
	year, ok := parseIntegerPath(c, "year", 1)
	if !ok {
		return
	}
	updated, err := years.Delete(c.Request.Context(), s.database, c.Param("feed_id"), year)
	writeChangedStatus(c, updated, err)
}

func (s *server) archiveYear(c *gin.Context) { s.setYearActive(c, false) }
func (s *server) restoreYear(c *gin.Context) { s.setYearActive(c, true) }

func (s *server) setYearActive(c *gin.Context, active bool) {
	year, ok := parseIntegerPath(c, "year", 1)
	if !ok {
		return
	}
	updated, err := years.SetActive(c.Request.Context(), s.database, c.Param("feed_id"), year, active)
	writeChangedStatus(c, updated, err)
}

func (s *server) listMonths(c *gin.Context) {
	year, ok := parseIntegerPath(c, "year", 1)
	if !ok {
		return
	}
	value, err := months.List(c.Request.Context(), s.database, c.Param("feed_id"), year)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) createMonth(c *gin.Context) {
	year, ok := parseIntegerPath(c, "year", 1)
	if !ok {
		return
	}
	month, ok := parseIntegerPath(c, "month", 2)
	if !ok {
		return
	}
	var input struct {
		SourceURL string `json:"source_url"`
	}
	if !bindJSON(c, &input) {
		return
	}
	value, err := services.CreateMonth(c.Request.Context(), s.database, c.Param("feed_id"), year, month, input.SourceURL, s.runtime)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeJSON(c, http.StatusCreated, value)
}

func (s *server) deleteMonth(c *gin.Context) {
	updated, err := months.Delete(c.Request.Context(), s.database, c.Param("month_id"))
	writeChangedStatus(c, updated, err)
}

func (s *server) archiveMonth(c *gin.Context) { s.setMonthActive(c, false) }
func (s *server) restoreMonth(c *gin.Context) { s.setMonthActive(c, true) }

func (s *server) setMonthActive(c *gin.Context, active bool) {
	updated, err := months.SetActive(c.Request.Context(), s.database, c.Param("month_id"), active)
	writeChangedStatus(c, updated, err)
}

func (s *server) forceFeedRefresh(c *gin.Context) {
	value, err := services.ForceFeedRefresh(c.Request.Context(), s.database, c.Param("feed_id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeJSON(c, http.StatusAccepted, value)
}

func (s *server) forceYearRefresh(c *gin.Context) {
	year, ok := parseIntegerPath(c, "year", 1)
	if !ok {
		return
	}
	value, err := services.ForceYearRefresh(c.Request.Context(), s.database, c.Param("feed_id"), year)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeJSON(c, http.StatusAccepted, value)
}

func (s *server) forceMonthRefresh(c *gin.Context) {
	value, err := services.ForceMonthRefresh(c.Request.Context(), s.database, c.Param("month_id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeJSON(c, http.StatusAccepted, value)
}

func (s *server) discoverMonth(c *gin.Context) {
	value, err := services.DiscoverMonth(c.Request.Context(), s.database, c.Param("month_id"), s.runtime)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) exportFeed(c *gin.Context) {
	s.writeExport(c, export.FeedScope(c.Param("feed_id")))
}

func (s *server) exportYear(c *gin.Context) {
	year, ok := parseIntegerPath(c, "year", 1)
	if !ok {
		return
	}
	s.writeExport(c, export.YearScope(c.Param("feed_id"), year))
}

func (s *server) exportMonth(c *gin.Context) {
	s.writeExport(c, export.MonthScope(c.Param("month_id")))
}

func (s *server) writeExport(c *gin.Context, scope export.Scope) {
	name, archiveBytes, err := export.Assemble(c.Request.Context(), s.database, scope, pdfFormatter{})
	if err != nil {
		if errors.Is(err, export.ErrNotFound) {
			c.Status(http.StatusNotFound)
		} else {
			c.Status(http.StatusInternalServerError)
		}
		return
	}
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", "attachment; filename=\""+name+"\"")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/zip", archiveBytes)
}

type searchInput struct {
	FeedID string `json:"feed_id"`
	Term   string `json:"term"`
	Year   int64  `json:"year"`
}

func (s *server) listSearches(c *gin.Context) {
	value, err := forum_searches.List(c.Request.Context(), s.database)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) createSearch(c *gin.Context) {
	var input searchInput
	if !bindJSON(c, &input) {
		return
	}
	input.FeedID, input.Term = strings.TrimSpace(input.FeedID), strings.TrimSpace(input.Term)
	if !domain.ValidSearchInput(input.Term, input.Year) {
		c.Status(http.StatusBadRequest)
		return
	}
	active, err := feeds.ActiveStatus(c.Request.Context(), s.database, input.FeedID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if active == nil {
		c.Status(http.StatusNotFound)
		return
	}
	if !*active {
		c.Status(http.StatusBadRequest)
		return
	}
	id, err := repositories.NewID()
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if err := forum_searches.Create(c.Request.Context(), s.database, id, input.FeedID, input.Term, input.Year); err != nil {
		if isUniqueViolation(err) {
			c.Status(http.StatusConflict)
		} else {
			c.Status(http.StatusInternalServerError)
		}
		return
	}
	value, err := forum_searches.Get(c.Request.Context(), s.database, id)
	if err != nil || value == nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusCreated, value)
}

func (s *server) updateSearch(c *gin.Context) {
	var input searchInput
	if !bindJSON(c, &input) {
		return
	}
	input.FeedID, input.Term = strings.TrimSpace(input.FeedID), strings.TrimSpace(input.Term)
	if !domain.ValidSearchInput(input.Term, input.Year) {
		c.Status(http.StatusBadRequest)
		return
	}
	id := c.Param("id")
	current, err := forum_searches.CurrentCriteria(c.Request.Context(), s.database, id)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if current == nil {
		c.Status(http.StatusNotFound)
		return
	}
	exists, err := feeds.Exists(c.Request.Context(), s.database, input.FeedID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !exists {
		c.Status(http.StatusNotFound)
		return
	}
	conflict, err := forum_searches.HasConflict(c.Request.Context(), s.database, input.FeedID, input.Year, id)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if conflict {
		c.Status(http.StatusConflict)
		return
	}
	changedCriteria := current.FeedID != input.FeedID || current.Term != input.Term || current.Year != input.Year
	updated, err := forum_searches.Update(c.Request.Context(), s.database, id, input.FeedID, input.Term, input.Year, changedCriteria)
	if err != nil {
		if isUniqueViolation(err) {
			c.Status(http.StatusConflict)
		} else {
			c.Status(http.StatusInternalServerError)
		}
		return
	}
	if !updated {
		c.Status(http.StatusNotFound)
		return
	}
	value, err := forum_searches.Get(c.Request.Context(), s.database, id)
	if err != nil || value == nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, value)
}

func (s *server) deleteSearch(c *gin.Context) {
	updated, err := forum_searches.Delete(c.Request.Context(), s.database, c.Param("id"))
	writeChangedStatus(c, updated, err)
}

type monthThreads struct {
	Month           int64                             `json:"month"`
	SourceLinked    bool                              `json:"source_linked"`
	ManualThreadURL *string                           `json:"manual_thread_url"`
	Threads         []forum_searches.DiscoveredThread `json:"threads"`
}

type searchResults struct {
	Search forum_searches.Search `json:"search"`
	Months []monthThreads        `json:"months"`
}

func (s *server) searchResults(c *gin.Context) {
	ctx := c.Request.Context()
	id := c.Param("id")
	search, err := forum_searches.Get(ctx, s.database, id)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if search == nil {
		c.Status(http.StatusNotFound)
		return
	}
	threads, err := forum_searches.Threads(ctx, s.database, id)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	linked, err := months.LinkedMonths(ctx, s.database, search.FeedID, search.Year)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	manual, err := forum_searches.ManualURLs(ctx, s.database, id)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	result := searchResults{Search: *search, Months: make([]monthThreads, 12)}
	for index := range result.Months {
		result.Months[index] = monthThreads{Month: int64(index + 1), Threads: []forum_searches.DiscoveredThread{}}
	}
	for _, value := range linked {
		if value >= 1 && value <= 12 {
			result.Months[value-1].SourceLinked = true
		}
	}
	for _, value := range manual {
		if value.Month >= 1 && value.Month <= 12 {
			result.Months[value.Month-1].ManualThreadURL = &value.URL
		}
	}
	for _, value := range threads {
		if value.Month >= 1 && value.Month <= 12 {
			bucket := &result.Months[value.Month-1]
			bucket.Threads = append(bucket.Threads, value)
		}
	}
	writeJSON(c, http.StatusOK, result)
}

func (s *server) setManualURL(c *gin.Context) {
	month, ok := parseIntegerPath(c, "month", 1)
	if !ok {
		return
	}
	var input struct {
		URL string `json:"url"`
	}
	if !bindJSON(c, &input) {
		return
	}
	input.URL = strings.TrimSpace(input.URL)
	if !domain.ValidMonth(month) || !domain.ValidManualThreadURL(input.URL) {
		c.Status(http.StatusBadRequest)
		return
	}
	affected, err := forum_searches.SetManualURL(c.Request.Context(), s.database, c.Param("id"), month, input.URL)
	if err != nil {
		c.Status(http.StatusNotFound)
	} else if affected != 1 {
		c.Status(http.StatusNotFound)
	} else {
		c.Status(http.StatusNoContent)
	}
}

func (s *server) deleteManualURL(c *gin.Context) {
	month, ok := parseIntegerPath(c, "month", 1)
	if !ok {
		return
	}
	if !domain.ValidMonth(month) {
		c.Status(http.StatusBadRequest)
		return
	}
	removed, err := forum_searches.RemoveManualURL(c.Request.Context(), s.database, c.Param("id"), month)
	writeChangedStatus(c, removed, err)
}

type discoverySummary struct {
	DiscoveredThreads int                   `json:"discovered_threads"`
	Search            forum_searches.Search `json:"search"`
}

func (s *server) discoverSearch(c *gin.Context) {
	id := c.Param("id")
	exists, err := forum_searches.Exists(c.Request.Context(), s.database, id)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !exists {
		c.Status(http.StatusNotFound)
		return
	}
	count, err := services.RunSearchDiscovery(c.Request.Context(), s.database, id, s.runtime)
	if err != nil {
		c.Status(http.StatusBadGateway)
		return
	}
	search, err := forum_searches.Get(c.Request.Context(), s.database, id)
	if err != nil || search == nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, discoverySummary{DiscoveredThreads: count, Search: *search})
}

type forumDiscoverySettings struct {
	IntervalSeconds int64 `json:"interval_seconds"`
}

func (s *server) getForumSettings(c *gin.Context) {
	interval, err := services.DiscoveryInterval(c.Request.Context(), s.database)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, forumDiscoverySettings{IntervalSeconds: interval})
}

func (s *server) setForumSettings(c *gin.Context) {
	var input forumDiscoverySettings
	if !bindJSON(c, &input) {
		return
	}
	if !domain.ValidDiscoveryInterval(input.IntervalSeconds) {
		c.Status(http.StatusBadRequest)
		return
	}
	if err := settings.Set(c.Request.Context(), s.database, "forum_discovery_interval_seconds", strconv.FormatInt(input.IntervalSeconds, 10)); err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	writeJSON(c, http.StatusOK, input)
}

type proxyView struct {
	Configured bool    `json:"configured"`
	Endpoint   *string `json:"endpoint"`
}

type feedProxyView struct {
	Mode       string  `json:"mode"`
	Configured bool    `json:"configured"`
	Endpoint   *string `json:"endpoint"`
}

func (s *server) getGlobalProxy(c *gin.Context) {
	raw, err := settings.Get(c.Request.Context(), s.database, "proxy_url")
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	view := sanitizedProxyView(raw)
	writeJSON(c, http.StatusOK, view)
}

func (s *server) setGlobalProxy(c *gin.Context) {
	var input struct {
		ProxyURL string `json:"proxy_url"`
	}
	if !bindJSON(c, &input) {
		return
	}
	parsed, err := proxy.ParseProxyURL(input.ProxyURL)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	raw := parsed.URL().String()
	if err := settings.Set(c.Request.Context(), s.database, "proxy_url", raw); err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	view := sanitizedProxyView(&raw)
	writeJSON(c, http.StatusOK, view)
}

func (s *server) clearGlobalProxy(c *gin.Context) {
	if err := settings.Delete(c.Request.Context(), s.database, "proxy_url"); err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *server) getFeedProxy(c *gin.Context) {
	value, err := feeds.GetProxyConfig(c.Request.Context(), s.database, c.Param("feed_id"))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if value == nil {
		c.Status(http.StatusNotFound)
		return
	}
	view := sanitizedProxyView(value.URL)
	writeJSON(c, http.StatusOK, feedProxyView{Mode: value.Mode, Configured: view.Configured, Endpoint: view.Endpoint})
}

func (s *server) setFeedProxy(c *gin.Context) {
	var input struct {
		Mode     string  `json:"mode"`
		ProxyURL *string `json:"proxy_url"`
	}
	if !bindJSON(c, &input) {
		return
	}
	var parsed *proxy.ProxyURL
	switch input.Mode {
	case "inherit", "direct":
		if input.ProxyURL != nil {
			c.Status(http.StatusBadRequest)
			return
		}
	case "custom":
		if input.ProxyURL == nil {
			c.Status(http.StatusBadRequest)
			return
		}
		value, err := proxy.ParseProxyURL(*input.ProxyURL)
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		parsed = &value
	default:
		c.Status(http.StatusBadRequest)
		return
	}
	var raw *string
	var endpoint *string
	if parsed != nil {
		value := parsed.URL().String()
		raw = &value
		sanitized := parsed.Sanitized()
		endpoint = &sanitized
	}
	updated, err := feeds.SetProxy(c.Request.Context(), s.database, c.Param("feed_id"), input.Mode, raw)
	if err != nil {
		c.Status(http.StatusInternalServerError)
	} else if !updated {
		c.Status(http.StatusNotFound)
	} else {
		writeJSON(c, http.StatusOK, feedProxyView{Mode: input.Mode, Configured: parsed != nil, Endpoint: endpoint})
	}
}

func sanitizedProxyView(raw *string) proxyView {
	if raw == nil {
		return proxyView{Configured: false}
	}
	parsed, err := proxy.ParseProxyURL(*raw)
	if err != nil {
		return proxyView{Configured: true}
	}
	endpoint := parsed.Sanitized()
	return proxyView{Configured: true, Endpoint: &endpoint}
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") || strings.Contains(message, "constraint failed")
}
