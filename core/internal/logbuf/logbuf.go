// Package logbuf giữ nhật ký dạng vòng (ring buffer) có số thứ tự để giao diện lấy phần mới.
package logbuf

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Line struct {
	Seq  int    `json:"seq"`
	Text string `json:"text"`
}

type Buffer struct {
	mu    sync.Mutex
	lines []Line
	seq   int
	max   int
	echo  func(string)
}

func New(max int, echo func(string)) *Buffer { return &Buffer{max: max, echo: echo} }

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func (b *Buffer) Add(s string) {
	s = strings.TrimRight(ansiRe.ReplaceAllString(s, ""), "\r\n")
	b.mu.Lock()
	b.seq++
	b.lines = append(b.lines, Line{b.seq, s})
	if len(b.lines) > b.max {
		b.lines = append([]Line(nil), b.lines[len(b.lines)-b.max*3/4:]...)
	}
	b.mu.Unlock()
	if b.echo != nil {
		b.echo(s)
	}
}

func (b *Buffer) Addf(format string, a ...any) {
	b.Add(time.Now().Format("[15:04:05] ") + fmt.Sprintf(format, a...))
}

// Since trả về các dòng có Seq > since (hoặc tất cả nếu client đã lỡ quá nhiều).
func (b *Buffer) Since(since int) []Line {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.lines) == 0 {
		return []Line{}
	}
	if since < b.lines[0].Seq-1 {
		since = 0
	}
	i := len(b.lines)
	for i > 0 && b.lines[i-1].Seq > since {
		i--
	}
	return append([]Line(nil), b.lines[i:]...)
}
