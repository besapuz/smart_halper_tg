package salutespeech

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client представляет клиент для SaluteSpeech API
type Client struct {
	baseURL    string
	apiKey     string
	secretKey  string
	httpClient *http.Client
}

// New создает новый клиент SaluteSpeech
func New(baseURL, apiKey, secretKey string) *Client {
	return &Client{
		baseURL:    baseURL,
		apiKey:     apiKey,
		secretKey:  secretKey,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

// RecognizeSpeech распознает речь из аудиоданных
func (c *Client) RecognizeSpeech(fileData []byte, fileName string) (string, error) {
	// 1. Загружаем файл
	fileID, err := c.uploadFile(fileData, fileName)
	if err != nil {
		return "", fmt.Errorf("failed to upload file: %w", err)
	}

	// 2. Создаем задачу на распознавание
	taskID, err := c.createRecognitionTask(fileID)
	if err != nil {
		return "", fmt.Errorf("failed to create task: %w", err)
	}

	// 3. Ожидаем завершения задачи
	result, err := c.waitForResult(taskID)
	if err != nil {
		return "", fmt.Errorf("failed to get result: %w", err)
	}

	return result, nil
}

// uploadFile загружает файл для распознавания
func (c *Client) uploadFile(fileData []byte, fileName string) (string, error) {
	url := c.baseURL + "/upload"

	req, err := http.NewRequest("POST", url, bytes.NewReader(fileData))
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upload failed with status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		FileID string `json:"file_id"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}

	return result.FileID, nil
}

// createRecognitionTask создает задачу на распознавание
func (c *Client) createRecognitionTask(fileID string) (string, error) {
	url := c.baseURL + "/recognition"

	payload := map[string]interface{}{
		"file_id":  fileID,
		"language": "ru-RU",
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("recognition task creation failed with status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}

	return result.TaskID, nil
}

// waitForResult ожидает завершения задачи
func (c *Client) waitForResult(taskID string) (string, error) {
	for i := 0; i < 60; i++ {
		status, err := c.checkStatus(taskID)
		if err != nil {
			return "", err
		}

		if status == "completed" {
			return c.getResult(taskID)
		} else if status == "failed" {
			return "", fmt.Errorf("recognition failed")
		}

		time.Sleep(5 * time.Second)
	}

	return "", fmt.Errorf("timeout waiting for recognition result")
}

// checkStatus проверяет статус задачи
func (c *Client) checkStatus(taskID string) (string, error) {
	url := fmt.Sprintf("%s/recognition/%s", c.baseURL, taskID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status check failed with status %d: %s", resp.StatusCode, string(body))
	}

	var status struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &status); err != nil {
		return "", err
	}

	return status.Status, nil
}

// getResult получает результат распознавания
func (c *Client) getResult(taskID string) (string, error) {
	url := fmt.Sprintf("%s/recognition/%s/result", c.baseURL, taskID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get result failed with status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		// Возможно, результат приходит как простой текст
		return string(body), nil
	}

	return result.Text, nil
}
