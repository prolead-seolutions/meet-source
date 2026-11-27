package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"prolead-meet/backend/internal/delivery/http/middleware"
	"prolead-meet/backend/internal/domain/entity"
	"prolead-meet/backend/internal/infrastructure/webhook"
	"prolead-meet/backend/internal/usecase"
)

type ProjectHandler struct {
	projectUsecase    usecase.ProjectUsecase
	webhookDispatcher webhook.Dispatcher
}

func NewProjectHandler(projectUsecase usecase.ProjectUsecase) *ProjectHandler {
	return &ProjectHandler{projectUsecase: projectUsecase}
}

func (h *ProjectHandler) SetWebhookDispatcher(wd webhook.Dispatcher) {
	h.webhookDispatcher = wd
}

type createProjectReq struct {
	Name         string `json:"name"`
	Organization string `json:"organization"`
	WebhookURL   string `json:"webhook_url"`
}

func (h *ProjectHandler) Create(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	callerKey, hasKey := middleware.GetAuthenticatedKey(r.Context())
	userID := middleware.GetAuthenticatedUserID(r.Context())
	if userID == "" && (!hasKey || callerKey.Role != "admin") {
		http.Error(w, `{"error":"forbidden: authentication or admin privileges required to create projects"}`, http.StatusForbidden)
		return
	}

	var req createProjectReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON body"}`, http.StatusBadRequest)
		return
	}

	// Fix #8: Prevent SSRF on Webhook URLs
	if err := validateWebhookURL(req.WebhookURL); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}

	project, err := h.projectUsecase.CreateProjectForOwner(r.Context(), userID, req.Name, req.Organization, req.WebhookURL)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(project)
}

func (h *ProjectHandler) List(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	projects, err := h.projectUsecase.ListProjects(r.Context())
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	// Tenant scoping — non-admin keys only see their own project; user sessions see owned + default workspace
	authPID := middleware.GetAuthenticatedProjectID(r.Context())
	callerKey, hasKey := middleware.GetAuthenticatedKey(r.Context())
	userID := middleware.GetAuthenticatedUserID(r.Context())
	userRole := middleware.GetAuthenticatedUserRole(r.Context())
	if !hasKey && userID == "" {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	if hasKey && callerKey.Role != "admin" {
		filtered := make([]entity.Project, 0, 1)
		for _, p := range projects {
			if p.ID == authPID {
				filtered = append(filtered, p)
			}
		}
		projects = filtered
	} else if !hasKey && userID != "" && userRole != "admin" {
		filtered := make([]entity.Project, 0, len(projects))
		for _, p := range projects {
			if p.OwnerID == userID || p.OwnerID == "" {
				filtered = append(filtered, p)
			}
		}
		projects = filtered
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(projects)
}

func (h *ProjectHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, `{"error":"project id required"}`, http.StatusBadRequest)
		return
	}
	id := parts[3]

	// Fix #2: BOLA check on project details
	authPID := middleware.GetAuthenticatedProjectID(r.Context())
	callerKey, hasKey := middleware.GetAuthenticatedKey(r.Context())
	if hasKey && authPID != "" && authPID != id {
		if callerKey.Role != "admin" {
			http.Error(w, `{"error":"unauthorized: cannot access foreign project details"}`, http.StatusForbidden)
			return
		}
	}

	project, err := h.projectUsecase.GetProject(r.Context(), id)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(project)
}

type testWebhookResp struct {
	Status     string `json:"status"`
	StatusCode int    `json:"status_code"`
	DurationMs int64  `json:"duration_ms"`
	URL        string `json:"url"`
	Error      string `json:"error,omitempty"`
}

func (h *ProjectHandler) TestWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, `{"error":"project id required"}`, http.StatusBadRequest)
		return
	}
	id := parts[3]

	// BOLA check: caller must belong to this project, be an admin key, or be a logged-in user session
	authPID := middleware.GetAuthenticatedProjectID(r.Context())
	callerKey, hasKey := middleware.GetAuthenticatedKey(r.Context())
	userID := middleware.GetAuthenticatedUserID(r.Context())
	if userID == "" && (!hasKey || (authPID != id && callerKey.Role != "admin")) {
		http.Error(w, `{"error":"unauthorized: cannot test webhook for foreign project"}`, http.StatusForbidden)
		return
	}

	project, err := h.projectUsecase.GetProject(r.Context(), id)
	if err != nil || project == nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	if project.WebhookURL == "" {
		http.Error(w, `{"error":"no webhook URL configured for this project"}`, http.StatusBadRequest)
		return
	}
	if err := validateWebhookURL(project.WebhookURL); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}

	start := time.Now()
	client := webhook.NewSafeHTTPClient(5 * time.Second)
	testPayload := map[string]any{
		"event":      "test.ping",
		"timestamp":  time.Now().UTC().Format(time.RFC3339),
		"message":    "ProLead Meet Webhook Verification Ping",
		"project_id": id,
	}
	bodyBytes, _ := json.Marshal(testPayload)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, project.WebhookURL, bytes.NewReader(bodyBytes))
	if err != nil {
		http.Error(w, `{"error":"could not construct request"}`, http.StatusInternalServerError)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ProLead-Webhook-Test/1.0")

	resp, err := client.Do(req)
	duration := time.Since(start).Milliseconds()

	result := testWebhookResp{
		URL:        project.WebhookURL,
		DurationMs: duration,
	}

	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
	} else {
		result.StatusCode = resp.StatusCode
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			result.Status = "delivered"
		} else {
			result.Status = "unsuccessful_status"
		}
		_ = resp.Body.Close()
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// GetDeadLetterEvents returns failed webhook deliveries for inspection.
// GET /api/v1/webhooks/dlq
func (h *ProjectHandler) GetDeadLetterEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var events []webhook.FailedDelivery
	if h.webhookDispatcher != nil {
		events = h.webhookDispatcher.GetFailedDeliveries()
	}
	if events == nil {
		events = []webhook.FailedDelivery{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(events)
}

// ReplayDeadLetterEvent replays a failed webhook delivery.
// POST /api/v1/webhooks/dlq/{id}/replay
func (h *ProjectHandler) ReplayDeadLetterEvent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 5 {
		http.Error(w, `{"error":"dead letter event id required"}`, http.StatusBadRequest)
		return
	}
	id := parts[4]

	if h.webhookDispatcher == nil {
		http.Error(w, `{"error":"webhook dispatcher not configured"}`, http.StatusInternalServerError)
		return
	}

	replayed, err := h.webhookDispatcher.ReplayFailedDelivery(id)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":   "replayed",
		"event_id": replayed.EventID,
		"target":   replayed.WebhookURL,
	})
}

// validateWebhookURL ensures webhook URLs are legitimate and prevents SSRF attacks. Fix #8.
func validateWebhookURL(rawURL string) error {
	if rawURL == "" {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return errors.New("invalid webhook URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("webhook URL must use http or https scheme")
	}
	host := u.Hostname()
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return errors.New("webhook URL cannot target localhost or loopback")
	}
	if host == "169.254.169.254" {
		return errors.New("webhook URL cannot target cloud metadata services")
	}

	isPrivate := func(ip net.IP) bool {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
	}

	if ip := net.ParseIP(host); ip != nil {
		if isPrivate(ip) {
			return errors.New("webhook URL cannot target internal private network addresses")
		}
	} else {
		// Resolve hostname to detect internal/private network targets or DNS rebinding
		if ips, err := net.LookupIP(host); err == nil {
			for _, resolvedIP := range ips {
				if isPrivate(resolvedIP) {
					return errors.New("webhook URL resolves to internal private network address")
				}
			}
		}
	}
	return nil
}
