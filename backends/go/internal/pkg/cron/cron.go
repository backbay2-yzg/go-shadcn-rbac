package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Spec 解析后的标准 5 段 Cron 表达式（分 时 日 月 周）。
type Spec struct {
	minute      [60]bool
	hour        [24]bool
	dom         [32]bool
	month       [13]bool
	dow         [7]bool
	domWildcard bool
	dowWildcard bool
}

// Parse 解析标准 5 段 Cron 表达式（支持 *、*/n、a-b、a,b,c、a-b/n 以及 @hourly/@daily/@weekly）。
func Parse(expr string) (*Spec, error) {
	expr = strings.TrimSpace(expr)
	switch expr {
	case "@hourly":
		expr = "0 * * * *"
	case "@daily", "@midnight":
		expr = "0 0 * * *"
	case "@weekly":
		expr = "0 0 * * 0"
	case "@monthly":
		expr = "0 0 1 * *"
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have 5 fields, got %d", len(fields))
	}
	var s Spec
	s.domWildcard = fields[2] == "*"
	s.dowWildcard = fields[4] == "*"
	if err := parseField(fields[0], 0, 59, s.minute[:]); err != nil {
		return nil, fmt.Errorf("minute: %w", err)
	}
	if err := parseField(fields[1], 0, 23, s.hour[:]); err != nil {
		return nil, fmt.Errorf("hour: %w", err)
	}
	if err := parseField(fields[2], 1, 31, s.dom[:]); err != nil {
		return nil, fmt.Errorf("day-of-month: %w", err)
	}
	if err := parseField(fields[3], 1, 12, s.month[:]); err != nil {
		return nil, fmt.Errorf("month: %w", err)
	}
	if err := parseDow(fields[4], s.dow[:]); err != nil {
		return nil, fmt.Errorf("day-of-week: %w", err)
	}
	return &s, nil
}

// Matches 判断给定 UTC 时间（按分钟粒度）是否命中该 Cron 表达式。
// 遵循标准 Vixie/POSIX Cron 语义：当日（dom）与周（dow）均非 '*' 时取并集（OR），否则取交集（AND）。
func (s *Spec) Matches(t time.Time) bool {
	u := t.UTC()
	if !s.minute[u.Minute()] || !s.hour[u.Hour()] || !s.month[int(u.Month())] {
		return false
	}
	domMatch := s.dom[u.Day()]
	dowMatch := s.dow[int(u.Weekday())]
	if !s.domWildcard && !s.dowWildcard {
		return domMatch || dowMatch
	}
	return domMatch && dowMatch
}

func parseDow(field string, dst []bool) error {
	var tmp [8]bool
	if err := parseField(field, 0, 7, tmp[:]); err != nil {
		return err
	}
	for i := 0; i < 7; i++ {
		dst[i] = tmp[i]
	}
	if tmp[7] {
		dst[0] = true // 7 与 0 均表示周日
	}
	return nil
}

func parseField(field string, min, max int, dst []bool) error {
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return fmt.Errorf("empty segment")
		}
		rangeStr, stepStr, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			n, err := strconv.Atoi(stepStr)
			if err != nil || n <= 0 {
				return fmt.Errorf("invalid step %q", stepStr)
			}
			step = n
		}
		var start, end int
		switch {
		case rangeStr == "*":
			start, end = min, max
		case strings.Contains(rangeStr, "-"):
			lo, hi, _ := strings.Cut(rangeStr, "-")
			a, err1 := strconv.Atoi(lo)
			b, err2 := strconv.Atoi(hi)
			if err1 != nil || err2 != nil || a < min || b > max || a > b {
				return fmt.Errorf("invalid range %q", rangeStr)
			}
			start, end = a, b
		default:
			v, err := strconv.Atoi(rangeStr)
			if err != nil || v < min || v > max {
				return fmt.Errorf("invalid value %q", rangeStr)
			}
			start = v
			if hasStep {
				end = max
			} else {
				end = v
			}
		}
		for i := start; i <= end; i += step {
			dst[i] = true
		}
	}
	return nil
}
