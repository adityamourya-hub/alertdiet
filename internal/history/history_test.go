package history

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func resp(ts ...int64) *Response {
	r := &Response{Status: "success"}
	r.Data.ResultType = "matrix"
	s := Series{Metric: map[string]string{"alertname": "A"}}
	for _, t := range ts {
		s.Values = append(s.Values, [2]any{float64(t), "1"})
	}
	r.Data.Result = []Series{s}
	return r
}

func TestEpisodes(t *testing.T) {
	eps, _, err := Episodes(resp(0, 60, 120, 600, 660, 6000), Window{Start: 0, End: 6000, Step: 60})
	if err != nil || len(eps) != 3 {
		t.Fatalf("got %d episodes, %v", len(eps), err)
	}
	if eps[0].Duration() != 180 || !eps[0].Cut || eps[1].Duration() != 120 || eps[1].Cut || !eps[2].Cut {
		t.Errorf("got %+v", eps)
	}
}

func TestReadRejectsWrongInput(t *testing.T) {
	for _, s := range []string{"hello", `{"status":"error","error":"boom"}`, `{"status":"success","data":{"resultType":"vector"}}`} {
		if _, err := Read(strings.NewReader(s)); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

// A firing that spans two requests must stay one firing, and no request may
// exceed the point limit.
func TestFetchJoinsChunks(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		a, _ := strconv.ParseInt(r.FormValue("start"), 10, 64)
		b, _ := strconv.ParseInt(r.FormValue("end"), 10, 64)
		if (b-a)/60+1 > 11000 {
			t.Errorf("asked for too many points")
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("token missing")
		}
		if q := r.FormValue("query"); q != `ALERTS{alertstate="firing",team="web"}` {
			t.Errorf("query %s", q)
		}
		var ts []int64
		for x := a; x <= b; x += 60 {
			if x >= 599400 && x <= 600600 {
				ts = append(ts, x)
			}
		}
		json.NewEncoder(w).Encode(resp(ts...))
	}))
	defer srv.Close()
	w := Window{Start: 0, End: 900000, Step: 60}
	c := &Client{HTTP: srv.Client(), Base: srv.URL + "/", Header: http.Header{"Authorization": {"Bearer tok"}}}
	got, err := c.Fetch(`team="web"`, w)
	if err != nil {
		t.Fatal(err)
	}
	eps, _, err := Episodes(got, w)
	if err != nil || calls != 2 || len(eps) != 1 || eps[0].Duration() != 1260 {
		t.Errorf("calls %d, episodes %+v, err %v", calls, eps, err)
	}
}
