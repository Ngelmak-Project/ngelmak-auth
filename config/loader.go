package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type loader struct{ errs []error }

func (l *loader) str(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func (l *loader) require(key string) string {
	v := l.str(key, "")
	if v == "" {
		l.errs = append(l.errs, fmt.Errorf("config: %s is required", key))
	}
	return v
}

func (l *loader) integer(key string, def int) int {
	s := l.str(key, "")
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("config: %s must be an integer", key))
		return def
	}
	return v
}

func (l *loader) duration(key string, def time.Duration) time.Duration {
	s := l.str(key, "")
	if s == "" {
		return def
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("config: %s must be a duration", key))
		return def
	}
	return d
}

func (l *loader) boolean(key string, def bool) bool {
	s := l.str(key, "")
	if s == "" {
		return def
	}
	v, err := strconv.ParseBool(s)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("config: %s must be a boolean", key))
		return def
	}
	return v
}

func (l *loader) envList(key string, def []string) []string {
	s := l.str(key, "")
	if s == "" {
		return def
	}
	var parts []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return def
	}
	return parts
}
