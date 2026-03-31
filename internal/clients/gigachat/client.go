package gigachat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client представляет клиент для GigaChat API
type Client struct {
	baseURL     string
	authURL     string
	clientID    string
	secretKey   string
	accessToken string
	tokenExpiry time.Time
	httpClient  *http.Client
}

// TokenResponse представляет ответ с токеном
type TokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

// ChatRequest представляет запрос к чату
type ChatRequest struct {
	Model          string    `json:"model"`
	Messages       []Message `json:"messages"`
	ProfanityCheck bool      `json:"profanity_check,omitempty"`
}

// Message представляет сообщение в чате
type Message struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

// ChatResponse представляет ответ от чата
type ChatResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// New создает новый клиент GigaChat
func New(baseURL, authURL, clientID, secretKey string) *Client {
	return &Client{
		baseURL:   baseURL,
		authURL:   authURL,
		clientID:  clientID,
		secretKey: secretKey,
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:    10,
				IdleConnTimeout: 30 * time.Second,
			},
		},
	}
}

// getToken получает токен доступа
func (c *Client) getToken() error {
	// Проверяем, не истек ли текущий токен
	if c.accessToken != "" && time.Now().Before(c.tokenExpiry) {
		return nil
	}

	url := c.authURL
	payload := "scope=GIGACHAT_API_PERS"

	req, err := http.NewRequest("POST", url, bytes.NewBufferString(payload))
	if err != nil {
		return fmt.Errorf("failed to create token request: %w", err)
	}

	// Устанавливаем заголовки согласно документации
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("RqUID", fmt.Sprintf("%d", time.Now().UnixNano()))

	// Формируем Basic Auth
	auth := fmt.Sprintf("Basic %s", c.secretKey)
	req.Header.Set("Authorization", auth)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to get token: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read token response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("token request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var tokenResp TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return fmt.Errorf("failed to parse token response: %w", err)
	}

	c.accessToken = tokenResp.AccessToken
	c.tokenExpiry = time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	return nil
}

// Chat отправляет запрос к GigaChat
func (c *Client) Chat(question string) (string, error) {
	if err := c.getToken(); err != nil {
		return "", fmt.Errorf("failed to get token: %w", err)
	}

	url := c.baseURL + "/chat/completions"

	request := ChatRequest{
		Model: "GigaChat-2-Max",
		Messages: []Message{
			{
				Role:    "user",
				Content: question,
			},
		},
		ProfanityCheck: true,
	}

	jsonData, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	// Устанавливаем заголовки согласно документации
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.accessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gigachat request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if len(chatResp.Choices) > 0 {
		return chatResp.Choices[0].Message.Content, nil
	}

	return "", fmt.Errorf("no response from GigaChat")
}

// ChatWithHistory отправляет запрос с историей сообщений
func (c *Client) ChatWithHistory(messages []Message) (string, error) {
	if err := c.getToken(); err != nil {
		return "", fmt.Errorf("failed to get token: %w", err)
	}

	url := c.baseURL + "/chat/completions"

	request := ChatRequest{
		Model:          "GigaChat-2-Max",
		Messages:       messages,
		ProfanityCheck: true,
	}

	jsonData, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.accessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gigachat request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if len(chatResp.Choices) > 0 {
		return chatResp.Choices[0].Message.Content, nil
	}

	return "", fmt.Errorf("no response from GigaChat")
}

// GetSummary получает краткую выжимку из текста
func (c *Client) GetSummary(text string) (string, error) {
	prompt := fmt.Sprintf(`Сделай краткую выжимку этого текста, выдели основные моменты и договоренности. 
Формат ответа:
- Основные темы обсуждения
- Принятые решения
- Договоренности
- Следующие шаги

Текст:
%s`, text)

	return c.Chat(prompt)
}

// AskQuestion задает вопрос по тексту встречи
func (c *Client) AskQuestion(transcription, question string) (string, error) {
	prompt := fmt.Sprintf(`Текст встречи:
%s

Вопрос: %s

Ответь на вопрос на основе текста встречи. Если ответа нет в тексте, скажи об этом.`, transcription, question)

	return c.Chat(prompt)
}
