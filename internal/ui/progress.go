package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

// IsTerminal reports whether w is attached to a Windows console.
func IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}

// Progress renders a lightweight download progress bar on stderr.
type Progress struct {
	mu      sync.Mutex
	out     io.Writer
	total   int64
	current int64
	enabled bool
	last    time.Time
}

func NewProgress(out io.Writer, total int64) *Progress {
	return &Progress{out: out, total: total, enabled: IsTerminal(out)}
}

func (p *Progress) Add(n int64) {
	if p == nil || n <= 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current += n
	if !p.enabled {
		return
	}
	now := time.Now()
	if !p.last.IsZero() && now.Sub(p.last) < 100*time.Millisecond && (p.total <= 0 || p.current < p.total) {
		return
	}
	p.last = now
	p.renderLocked()
}

func (p *Progress) Done() {
	if p == nil || !p.enabled {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.renderLocked()
	fmt.Fprintln(p.out)
}

func (p *Progress) renderLocked() {
	line := "Downloading"
	if p.total > 0 {
		pct := int(float64(p.current) * 100 / float64(p.total))
		if pct > 100 {
			pct = 100
		}
		filled := pct / 4
		bar := strings.Repeat("=", filled) + strings.Repeat(" ", 25-filled)
		line = fmt.Sprintf("Downloading [%s] %3d%% %s / %s", bar, pct, FormatBytes(p.current), FormatBytes(p.total))
	} else {
		line = fmt.Sprintf("Downloading %s", FormatBytes(p.current))
	}
	fmt.Fprintf(p.out, "\r%-78s", line)
}

func FormatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for value := n / unit; value >= unit; value /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
