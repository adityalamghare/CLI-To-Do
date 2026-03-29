package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	supabaseURLVar = "SUPABASE_URL"
	supabaseKeyVar = "SUPABASE_ANON_KEY"
)

type task struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Completed bool   `json:"completed"`
	CreatedAt string `json:"created_at"`
}

type supabaseClient struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func newSupabaseClientFromEnv() (*supabaseClient, error) {
	loadedFrom := loadDotEnv()

	baseURL := strings.TrimSpace(os.Getenv(supabaseURLVar))
	apiKey := strings.TrimSpace(os.Getenv(supabaseKeyVar))

	if baseURL == "" || apiKey == "" {
		if loadedFrom == "" {
			cwd, _ := os.Getwd()
			return nil, fmt.Errorf("supabase config missing: set %s and %s or create %s", supabaseURLVar, supabaseKeyVar, filepath.Join(cwd, ".env"))
		}
		return nil, fmt.Errorf("supabase config missing in %s: set %s and %s", loadedFrom, supabaseURLVar, supabaseKeyVar)
	}

	return &supabaseClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http: &http.Client{
			Timeout: 10 * time.Second,
		},
	}, nil
}

func loadDotEnv() string {
	for _, path := range envSearchPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}

			parts := strings.SplitN(line, "=", 2)
			if len(parts) != 2 {
				continue
			}

			key := strings.TrimSpace(parts[0])
			value := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
			if key == "" || os.Getenv(key) != "" {
				continue
			}

			_ = os.Setenv(key, value)
		}

		return path
	}

	return ""
}

func envSearchPaths() []string {
	paths := []string{".env", ".env.local"}

	execPath, err := os.Executable()
	if err == nil {
		execDir := filepath.Dir(execPath)
		paths = append(paths, filepath.Join(execDir, ".env"))
		paths = append(paths, filepath.Join(execDir, ".env.local"))
	}

	return paths
}

func (c *supabaseClient) fetchTasks() ([]task, error) {
	body, err := c.request(http.MethodGet, "tasks?select=*&order=created_at.asc", nil)
	if err != nil {
		return nil, err
	}

	var tasks []task
	if err := json.Unmarshal(body, &tasks); err != nil {
		return nil, err
	}

	return tasks, nil
}

func (c *supabaseClient) createTask(title string) (task, error) {
	payload, err := json.Marshal([]map[string]any{
		{
			"title":     title,
			"completed": false,
		},
	})
	if err != nil {
		return task{}, err
	}

	body, err := c.request(http.MethodPost, "tasks", payload)
	if err != nil {
		return task{}, err
	}

	var created []task
	if err := json.Unmarshal(body, &created); err != nil {
		return task{}, err
	}
	if len(created) == 0 {
		return task{}, errors.New("supabase returned no task after creation")
	}

	return created[0], nil
}

func (c *supabaseClient) updateTaskCompleted(id int64, completed bool) error {
	payload, err := json.Marshal(map[string]bool{
		"completed": completed,
	})
	if err != nil {
		return err
	}

	_, err = c.request(http.MethodPatch, fmt.Sprintf("tasks?id=eq.%d", id), payload)
	return err
}

func (c *supabaseClient) request(method, path string, body []byte) ([]byte, error) {
	req, err := http.NewRequest(method, c.baseURL+"/rest/v1/"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	req.Header.Set("apikey", c.apiKey)
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	switch method {
	case http.MethodPost:
		req.Header.Set("Prefer", "return=representation")
	case http.MethodPatch:
		req.Header.Set("Prefer", "return=minimal")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("supabase request failed: %s", strings.TrimSpace(string(respBody)))
	}

	return respBody, nil
}
