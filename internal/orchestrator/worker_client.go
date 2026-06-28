package orchestrator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// HTTPWorkerClient 通过 HTTP 调用执行层
type HTTPWorkerClient struct {
	client *http.Client
}

func NewHTTPWorkerClient() *HTTPWorkerClient {
	return &HTTPWorkerClient{
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

// SubmitTask 提交任务到 Worker，返回 executorId
func (c *HTTPWorkerClient) SubmitTask(workerURL string, payload map[string]interface{}) (string, error) {
	url := workerURL + "/api/v1/worker/submit"
	resp, err := c.post(url, payload)
	if err != nil {
		return "", err
	}

	code, _ := resp["code"].(float64)
	if int(code) != 0 {
		msg, _ := resp["message"].(string)
		return "", fmt.Errorf("worker submit failed: %s", msg)
	}

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("invalid response data")
	}

	executorID, _ := data["executorId"].(string)
	if executorID == "" {
		return "", fmt.Errorf("empty executorId in response")
	}
	return executorID, nil
}

// QueryStatus 查询任务状态
func (c *HTTPWorkerClient) QueryStatus(workerURL string, executorID string) (map[string]interface{}, error) {
	url := fmt.Sprintf("%s/api/v1/worker/status?executorId=%s", workerURL, executorID)
	resp, err := c.get(url)
	if err != nil {
		return nil, err
	}

	if data, ok := resp["data"].(map[string]interface{}); ok {
		return data, nil
	}
	return resp, nil
}

// StopTask 停止任务
func (c *HTTPWorkerClient) StopTask(workerURL string, executorID string) error {
	url := workerURL + "/api/v1/worker/stop"
	_, err := c.post(url, map[string]interface{}{"executorId": executorID})
	return err
}

func (c *HTTPWorkerClient) post(url string, body interface{}) (map[string]interface{}, error) {
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	resp, err := c.client.Post(url, "application/json", bytes.NewReader(jsonBody))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *HTTPWorkerClient) get(url string) (map[string]interface{}, error) {
	resp, err := c.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return result, nil
}
