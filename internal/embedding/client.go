package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	Base, Key, Model string
}

func (c Client) Enabled() bool { return c.Base != "" && c.Model != "" }

func (c Client) Vector(ctx context.Context, text string) (string, int, error) {
	encoded, err := json.Marshal(map[string]string{"input": text, "model": c.Model})
	if err != nil {
		return "", 0, err
	}
	request, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.Base, "/")+"/embeddings", bytes.NewReader(encoded))
	if err != nil {
		return "", 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		request.Header.Set("Authorization", "Bearer "+c.Key)
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return "", 0, err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return "", 0, fmt.Errorf("embedding provider HTTP %d", response.StatusCode)
	}
	var result struct {
		Data []struct{ Embedding []float64 }
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
		return "", 0, err
	}
	if len(result.Data) != 1 || len(result.Data[0].Embedding) == 0 || len(result.Data[0].Embedding) > 16000 {
		return "", 0, errors.New("invalid embedding dimensions")
	}
	vector := result.Data[0].Embedding
	parts := make([]string, len(vector))
	nonzero := false
	for i, value := range vector {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return "", 0, errors.New("non-finite embedding")
		}
		if value != 0 {
			nonzero = true
		}
		parts[i] = strconv.FormatFloat(value, 'g', -1, 64)
	}
	if !nonzero {
		return "", 0, errors.New("zero embedding")
	}
	return "[" + strings.Join(parts, ",") + "]", len(vector), nil
}
