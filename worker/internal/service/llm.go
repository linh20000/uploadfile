package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

type LLMService struct {
	apiBase string
	model   string
}

func NewLLMService() *LLMService {
	return &LLMService{
		apiBase: os.Getenv("LLM_API_BASE"),
		model:   os.Getenv("LLM_MODEL"),
	}
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatCompletionRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
}

type ChatCompletionResponse struct {
	Choices []struct {
		Message ChatMessage `json:"message"`
	} `json:"choices"`
}

func (s *LLMService) AnalyzeFile(ctx context.Context, fileName string, filePreview string) (string, error) {
	if s.apiBase == "" {
		return "", fmt.Errorf("LLM_API_BASE not configured")
	}

	prompt := fmt.Sprintf(`Hãy phân tích file '%s' dựa trên nội dung xem trước sau:
---
%s
---
Bạn phải trả về kết quả dưới dạng JSON duy nhất, không có văn bản thừa, theo cấu trúc sau:
{
  "category": "Loại tài liệu",
  "summary": "Tóm tắt nội dung chính bằng tiếng Việt",
  "security_risk": "Low/Medium/High",
  "security_reason": "Lý do rủi ro hoặc các dữ liệu nhạy cảm phát hiện được",
  "extracted_fields": { "Ngày": "...", "Đối tác": "...", "Số tiền": "...", "Khác": "..." },
  "compliance_status": "Pass/Fail/Warning",
  "compliance_reason": "Lý do tuân thủ hoặc vi phạm",
  "keywords": ["từ khóa 1", "từ khóa 2"]
}
Hãy trả lời bằng Tiếng Việt cho các phần text.`, fileName, filePreview)

	reqBody := ChatCompletionRequest{
		Model: s.model,
		Messages: []ChatMessage{
			{Role: "system", Content: "Bạn là một hệ thống phân tích tài liệu tự động. Bạn chỉ được phép trả về JSON chuẩn."},
			{Role: "user", Content: prompt},
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/chat/completions", s.apiBase)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("LLM API error: %d - %s", resp.StatusCode, string(body))
	}

	var res ChatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}

	if len(res.Choices) > 0 {
		return res.Choices[0].Message.Content, nil
	}

	return "No analysis available.", nil
}
