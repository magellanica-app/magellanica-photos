package parse

import (
	"log/slog"
	"time"
)

// Stages times the parts of one piece of work and logs them as one line when
// MEDIA_TASK_TIMINGS is set. A nil Stages does nothing.
type Stages struct {
	name        string
	start, last time.Time
	attrs       []any
}

// StartStages starts timing the work called name.
func StartStages(name string) *Stages {
	if !mediaTaskTimings() {
		return nil
	}
	now := time.Now()
	return &Stages{name: name, start: now, last: now}
}

// Mark ends the stage that began at the previous mark.
func (s *Stages) Mark(stage string) {
	if s == nil {
		return
	}
	now := time.Now()
	s.attrs = append(s.attrs, stage+"_us", now.Sub(s.last).Microseconds())
	s.last = now
}

// Done logs the stages that were marked and the time of the whole work.
func (s *Stages) Done() {
	if s == nil {
		return
	}
	slog.Info(s.name, append(s.attrs, "total_us", time.Since(s.start).Microseconds())...)
}
