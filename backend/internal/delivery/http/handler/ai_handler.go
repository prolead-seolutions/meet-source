package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// AIHandler generates structured meeting summaries.
// Fix #12 & Gap #9: Gemini LLM integration via GEMINI_API_KEY with heuristic fallback.
type AIHandler struct {
	geminiAPIKey string
	httpClient   *http.Client
}

func NewAIHandler() *AIHandler {
	return &AIHandler{
		geminiAPIKey: strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		httpClient:   &http.Client{Timeout: 15 * time.Second},
	}
}

type SummaryRequest struct {
	RoomCode     string   `json:"room_code"`
	Transcripts  []string `json:"transcripts"`
	ChatMessages []string `json:"chat_messages"`
}

type ActionItem struct {
	Task   string `json:"task"`
	Owner  string `json:"owner"`
	Status string `json:"status"`
}

type SummaryResponse struct {
	RoomCode        string       `json:"room_code"`
	GeneratedAt     time.Time    `json:"generated_at"`
	Summary         string       `json:"summary"`
	KeyDecisions    []string     `json:"key_decisions"`
	ActionItems     []ActionItem `json:"action_items"`
	TopicsCovered   []string     `json:"topics_covered"`
	ParticipantMsgs int          `json:"participant_message_count"`
}

func (h *AIHandler) GenerateSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req SummaryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON request"}`, http.StatusBadRequest)
		return
	}

	var resp SummaryResponse
	if h.geminiAPIKey != "" && (len(req.Transcripts) > 0 || len(req.ChatMessages) > 0) {
		if geminiResp, err := h.generateGeminiSummary(r.Context(), &req); err == nil {
			resp = *geminiResp
		} else {
			resp = h.buildSummary(&req)
		}
	} else {
		resp = h.buildSummary(&req)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *AIHandler) generateGeminiSummary(ctx context.Context, req *SummaryRequest) (*SummaryResponse, error) {
	allLines := append(req.Transcripts, req.ChatMessages...)
	transcriptText := strings.Join(allLines, "\n")

	prompt := fmt.Sprintf(`You are an executive meeting assistant. Analyze this meeting transcript and chat log from room %s.
Return ONLY a valid JSON object with the following schema:
{
  "summary": "Concise 2-3 sentence overview of the meeting",
  "key_decisions": ["decision 1", "decision 2"],
  "action_items": [{"task": "task description", "owner": "owner name or Team", "status": "Pending"}],
  "topics_covered": ["topic 1", "topic 2"]
}

Meeting Content:
%s`, req.RoomCode, transcriptText)

	reqPayload := map[string]any{
		"contents": []map[string]any{
			{
				"parts": []map[string]string{
					{"text": prompt},
				},
			},
		},
		"generationConfig": map[string]any{
			"responseMimeType": "application/json",
		},
	}

	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, err
	}

	apiURL := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/gemini-1.5-flash:generateContent?key=%s", h.geminiAPIKey)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := h.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		return nil, fmt.Errorf("gemini API error status: %d", httpResp.StatusCode)
	}

	var geminiResult struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}

	if err := json.NewDecoder(httpResp.Body).Decode(&geminiResult); err != nil {
		return nil, err
	}

	if len(geminiResult.Candidates) == 0 || len(geminiResult.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("empty response from gemini")
	}

	rawJSON := geminiResult.Candidates[0].Content.Parts[0].Text
	var parsed struct {
		Summary       string       `json:"summary"`
		KeyDecisions  []string     `json:"key_decisions"`
		ActionItems   []ActionItem `json:"action_items"`
		TopicsCovered []string     `json:"topics_covered"`
	}

	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		return nil, err
	}

	return &SummaryResponse{
		RoomCode:        req.RoomCode,
		GeneratedAt:     time.Now().UTC(),
		Summary:         parsed.Summary,
		KeyDecisions:    parsed.KeyDecisions,
		ActionItems:     parsed.ActionItems,
		TopicsCovered:   parsed.TopicsCovered,
		ParticipantMsgs: len(allLines),
	}, nil
}

// buildSummary performs structured extraction from transcripts and chat. Fix #12.
func (h *AIHandler) buildSummary(req *SummaryRequest) SummaryResponse {
	allLines := append(req.Transcripts, req.ChatMessages...)

	var decisions []string
	var actionItems []ActionItem
	topicSet := map[string]bool{}

	// Decision keywords
	decisionKeywords := []string{"decided", "agreed", "will use", "going with", "approved", "confirmed", "choose", "chosen"}
	// Action keywords
	actionKeywords := []string{"todo", "action:", "will do", "action item", "responsible for", "assigned to", "needs to", "should", "must"}
	// Topic detection (simple noun-phrase keywords)
	topicKeywords := map[string]string{
		"webrtc": "WebRTC / Real-time Media", "sfu": "SFU Architecture",
		"api": "API Design", "database": "Database", "auth": "Authentication",
		"deploy": "Deployment", "docker": "Containerization", "test": "Testing",
		"bug": "Bug Fix", "feature": "Feature Planning", "design": "UI/UX Design",
		"security": "Security", "performance": "Performance", "scalability": "Scalability",
		"recording": "Recording", "screen": "Screen Sharing", "chat": "Chat",
	}

	for _, line := range allLines {
		lower := strings.ToLower(line)

		// Decision detection
		for _, kw := range decisionKeywords {
			if strings.Contains(lower, kw) {
				decisions = append(decisions, strings.TrimSpace(line))
				break
			}
		}

		// Action item detection
		for _, kw := range actionKeywords {
			if strings.Contains(lower, kw) {
				owner, task := extractOwnerTask(line)
				actionItems = append(actionItems, ActionItem{
					Task:   task,
					Owner:  owner,
					Status: "Pending",
				})
				break
			}
		}

		// Topic detection
		for kw, label := range topicKeywords {
			if strings.Contains(lower, kw) {
				topicSet[label] = true
			}
		}
	}

	// Deduplicate decisions
	decisions = deduplicate(decisions)

	// Deduplicate action items
	actionItems = deduplicateActions(actionItems)

	// Fallback defaults when nothing was detected
	if len(decisions) == 0 && len(allLines) > 0 {
		decisions = []string{"Meeting concluded — no explicit decisions recorded in transcripts."}
	}
	if len(actionItems) == 0 {
		actionItems = []ActionItem{
			{Task: "Review meeting recording and notes", Owner: "All Participants", Status: "Pending"},
		}
	}

	// Build topic list
	topics := make([]string, 0, len(topicSet))
	for topic := range topicSet {
		topics = append(topics, topic)
	}
	sort.Strings(topics)

	// Build summary paragraph
	var summary string
	msgCount := len(allLines)
	switch {
	case msgCount == 0:
		summary = "The meeting took place with active audio and video participation. No text transcripts or chat entries were recorded."
	case msgCount < 10:
		summary = "A brief discussion was held. Key points were exchanged verbally with minimal text interaction."
	default:
		summary = "An active discussion was held across " + req.RoomCode + " with " +
			itoa(msgCount) + " conversational exchanges covering " +
			itoa(len(topics)) + " distinct topics."
	}

	return SummaryResponse{
		RoomCode:        req.RoomCode,
		GeneratedAt:     time.Now().UTC(),
		Summary:         summary,
		KeyDecisions:    decisions,
		ActionItems:     actionItems,
		TopicsCovered:   topics,
		ParticipantMsgs: msgCount,
	}
}

// extractOwnerTask parses "Owner: task description" patterns.
func extractOwnerTask(line string) (owner, task string) {
	if idx := strings.Index(line, ":"); idx > 0 && idx < 30 {
		owner = strings.TrimSpace(line[:idx])
		task = strings.TrimSpace(line[idx+1:])
		if owner == "" {
			owner = "Team"
		}
		return
	}
	return "Team", strings.TrimSpace(line)
}

func deduplicate(ss []string) []string {
	seen := map[string]bool{}
	out := ss[:0]
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func deduplicateActions(items []ActionItem) []ActionItem {
	seen := map[string]bool{}
	out := items[:0]
	for _, item := range items {
		if !seen[item.Task] {
			seen[item.Task] = true
			out = append(out, item)
		}
	}
	return out
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
