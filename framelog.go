package main

import (
	"fmt"
	"time"
)

// frameLog measures, each second the canvas paints, how often it painted,
// how long paint took on the CPU, how many tiles it drew, and how long
// after a finger's or the pencil's input the frame showing it painted:
// for the debug pane (debug.go).
type frameLog struct {
	start, last   time.Time
	frames        int
	worst, cpu    time.Duration
	tiles         int
	input         time.Time // the input not yet painted
	lag, worstLag time.Duration
	lags          int
}

func (f *frameLog) inputNow() {
	if f.input.IsZero() {
		f.input = time.Now()
	}
}

func (f *frameLog) painted(began time.Time, tiles int) (line string) {
	now := time.Now()
	if f.start.IsZero() || now.Sub(f.last) > 500*time.Millisecond {
		*f = frameLog{start: now, last: now, input: f.input}
	} else {
		f.worst = max(f.worst, now.Sub(f.last))
	}
	f.frames++
	f.cpu += now.Sub(began)
	f.tiles += tiles
	if !f.input.IsZero() {
		l := now.Sub(f.input)
		f.lag += l
		f.worstLag = max(f.worstLag, l)
		f.lags++
		f.input = time.Time{}
	}
	f.last = now
	if el := now.Sub(f.start); el >= time.Second && f.frames > 1 {
		lag := time.Duration(0)
		if f.lags > 0 {
			lag = f.lag / time.Duration(f.lags)
		}
		line = fmt.Sprintf("%.0f fps  最大間隔 %v  描画 %v\nタイル描画 %d 枚/秒  入力→描画 %v",
			float64(f.frames-1)/el.Seconds(), f.worst.Round(time.Millisecond),
			(f.cpu / time.Duration(f.frames)).Round(10*time.Microsecond), f.tiles,
			lag.Round(100*time.Microsecond))
		*f = frameLog{start: now, last: now}
	}
	return line
}
