// Package acks reads records of people responding to alerts: acknowledging
// them or snoozing them. They are the ground truth that firing history lacks.
package acks

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Ack is one response to an alert. Labels narrow it to one series, such as
// node=web-3. A label the response leaves empty matches any series.
type Ack struct {
	Alert  string
	At     int64 // Unix seconds
	Labels map[string]string
}

// Read parses a CSV file with a header row. It needs an "alert" column and a
// "time" column. The time is RFC 3339 or Unix seconds. Any other column is a
// label to match, such as "node"; an empty cell matches any value.
func Read(r io.Reader) ([]Ack, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("acks file has no header row: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	ai, hasAlert := col["alert"]
	ti, hasTime := col["time"]
	if !hasAlert || !hasTime {
		return nil, errors.New(`acks file needs "alert" and "time" columns`)
	}
	var out []Ack
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		line, _ := cr.FieldPos(0)
		if ai >= len(rec) || ti >= len(rec) {
			return nil, fmt.Errorf("line %d: missing a column", line)
		}
		name := strings.TrimSpace(rec[ai])
		if name == "" {
			return nil, fmt.Errorf("line %d: alert name is empty", line)
		}
		at, err := parseTime(strings.TrimSpace(rec[ti]))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		a := Ack{Alert: name, At: at, Labels: map[string]string{}}
		for k, i := range col {
			if k == "alert" || k == "time" || i >= len(rec) {
				continue
			}
			if v := strings.TrimSpace(rec[i]); v != "" {
				a.Labels[k] = v
			}
		}
		out = append(out, a)
	}
	if len(out) == 0 {
		return nil, errors.New("acks file has no rows")
	}
	return out, nil
}

func parseTime(s string) (int64, error) {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n <= 0 {
			return 0, fmt.Errorf("time %q is not after 1970", s)
		}
		return n, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0, fmt.Errorf("time %q is not RFC 3339 or Unix seconds", s)
	}
	return t.Unix(), nil
}
