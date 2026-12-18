// Package history reads Prometheus ALERTS data and turns samples into episodes.
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Query selects every alert while it was firing.
const Query = `ALERTS{alertstate="firing"}`

// maxPoints stays below Prometheus's limit of 11,000 points per series.
const maxPoints = 10000

// Episode is one continuous firing of one alert series. Times are Unix seconds.
type Episode struct {
	Rule       string
	Series     string
	Labels     map[string]string
	Start, End int64
	// Cut is true when the episode touches the edge of the history, so its
	// real length is unknown.
	Cut bool
	// Acted is true when a person acknowledged or snoozed this firing. Such
	// firings are never counted as removable.
	Acted bool
}

// Duration is the firing time in seconds.
func (e Episode) Duration() int64 { return e.End - e.Start }

// Window is the time range and sampling step the history covers.
type Window struct{ Start, End, Step int64 }

type Series struct {
	Metric map[string]string `json:"metric"`
	Values [][2]any          `json:"values"`
}

// Response is the body of a Prometheus query_range call.
type Response struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	Data   struct {
		ResultType string   `json:"resultType"`
		Result     []Series `json:"result"`
	} `json:"data"`
}

// Read parses a saved query_range response.
func Read(r io.Reader) (*Response, error) {
	var resp Response
	if err := json.NewDecoder(r).Decode(&resp); err != nil {
		return nil, fmt.Errorf("not a Prometheus query_range response: %w", err)
	}
	if resp.Status != "success" {
		return nil, fmt.Errorf("Prometheus returned status %q: %s", resp.Status, resp.Error)
	}
	if resp.Data.ResultType != "matrix" {
		return nil, fmt.Errorf("expected a matrix from query_range, got %q", resp.Data.ResultType)
	}
	return &resp, nil
}

// Client reads from a Prometheus-compatible API.
type Client struct {
	HTTP   *http.Client
	Base   string
	Header http.Header
}

func (c *Client) get(path string, q url.Values) (*http.Response, error) {
	u, err := url.Parse(strings.TrimRight(c.Base, "/") + path)
	if err != nil {
		return nil, err
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	for k, v := range c.Header {
		req.Header[k] = v
	}
	return c.HTTP.Do(req)
}

// Fetch queries the alert history in chunks small enough for Prometheus's
// point limit. match holds extra label matchers, such as team="web".
func (c *Client) Fetch(match string, w Window) (*Response, error) {
	if w.Step <= 0 || w.End <= w.Start {
		return nil, errors.New("invalid time range or step")
	}
	query := Query
	if match != "" {
		query = `ALERTS{alertstate="firing",` + match + `}`
	}
	out := &Response{Status: "success"}
	out.Data.ResultType = "matrix"
	for from := w.Start; from <= w.End; from += maxPoints * w.Step {
		to := min(from+(maxPoints-1)*w.Step, w.End)
		res, err := c.get("/api/v1/query_range", url.Values{
			"query": {query},
			"start": {strconv.FormatInt(from, 10)},
			"end":   {strconv.FormatInt(to, 10)},
			"step":  {strconv.FormatInt(w.Step, 10)},
		})
		if err != nil {
			return nil, err
		}
		part, err := Read(res.Body)
		res.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", res.Status, err)
		}
		out.Data.Result = append(out.Data.Result, part.Data.Result...)
	}
	return out, nil
}

// SeriesKey is a stable identity for a label set.
func SeriesKey(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%q=%q,", k, m[k])
	}
	return b.String()
}

// Episodes joins consecutive samples into firings. A zero window is inferred
// from the data.
func Episodes(resp *Response, w Window) ([]Episode, Window, error) {
	times := map[string][]int64{}
	labels := map[string]map[string]string{}
	for _, s := range resp.Data.Result {
		if s.Metric["alertname"] == "" {
			return nil, w, errors.New("a series has no alertname label; export the ALERTS metric")
		}
		if st := s.Metric["alertstate"]; st != "" && st != "firing" {
			continue
		}
		k := SeriesKey(s.Metric)
		labels[k] = s.Metric
		for _, v := range s.Values {
			t, ok := v[0].(float64)
			if !ok {
				return nil, w, fmt.Errorf("bad timestamp %v", v[0])
			}
			times[k] = append(times[k], int64(t))
		}
	}
	for k := range times {
		sort.Slice(times[k], func(i, j int) bool { return times[k][i] < times[k][j] })
	}
	if w.Step == 0 {
		for _, ts := range times {
			for i := 1; i < len(ts); i++ {
				if d := ts[i] - ts[i-1]; d > 0 && (w.Step == 0 || d < w.Step) {
					w.Step = d
				}
			}
		}
		if w.Step == 0 {
			w.Step = 60
		}
	}
	if w.End == 0 {
		for _, ts := range times {
			if len(ts) == 0 {
				continue
			}
			if w.Start == 0 || ts[0] < w.Start {
				w.Start = ts[0]
			}
			w.End = max(w.End, ts[len(ts)-1])
		}
	}
	var out []Episode
	for k, ts := range times {
		for i := 0; i < len(ts); {
			j := i
			// Allow half a step of jitter before calling it a new firing.
			for j+1 < len(ts) && ts[j+1]-ts[j] <= w.Step*3/2 {
				j++
			}
			out = append(out, Episode{
				Rule: labels[k]["alertname"], Series: k, Labels: labels[k],
				Start: ts[i], End: ts[j] + w.Step,
				Cut: ts[i] < w.Start+w.Step || ts[j] > w.End-w.Step,
			})
			i = j + 1
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].Series < out[j].Series
	})
	return out, w, nil
}

// Days is the length of the window.
func (w Window) Days() float64 {
	return (time.Duration(w.End-w.Start) * time.Second).Hours() / 24
}
