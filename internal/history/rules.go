package history

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Rule is the current setting of one alerting rule.
type Rule struct {
	File    string
	Group   string
	For     int64
	KeepFor int64
}

// ReadRules parses a Prometheus /api/v1/rules response. Rules are keyed by
// alert name; one name can have several definitions.
func ReadRules(r io.Reader) (map[string][]Rule, error) {
	var body struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Data   struct {
			Groups []struct {
				Name  string `json:"name"`
				File  string `json:"file"`
				Rules []struct {
					Type     string  `json:"type"`
					Name     string  `json:"name"`
					Duration float64 `json:"duration"`
					KeepFor  float64 `json:"keepFiringFor"`
				} `json:"rules"`
			} `json:"groups"`
		} `json:"data"`
	}
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return nil, fmt.Errorf("not a Prometheus rules response: %w", err)
	}
	if body.Status != "success" {
		return nil, fmt.Errorf("Prometheus returned status %q: %s", body.Status, body.Error)
	}
	out := map[string][]Rule{}
	for _, g := range body.Data.Groups {
		for _, x := range g.Rules {
			if x.Type == "alerting" {
				out[x.Name] = append(out[x.Name], Rule{g.File, g.Name, int64(x.Duration), int64(x.KeepFor)})
			}
		}
	}
	return out, nil
}

// FetchRules reads the rules a Prometheus server is running.
func (c *Client) FetchRules() (map[string][]Rule, error) {
	res, err := c.get("/api/v1/rules", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("reading rules: %s", res.Status)
	}
	return ReadRules(res.Body)
}
