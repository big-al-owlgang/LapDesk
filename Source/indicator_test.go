package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskbarClock(t *testing.T) {
	const open = `{"open":0,"projects":["Private project"],"profiles":[{"notes":"Private notes","rate":5000}],"laps":[`
	const live = `{"p":0,"s":123456,"draft":true}`
	const previous = `{"p":0,"s":1000,"e":100555,"draft":true}`
	cases := []struct {
		data string
		at   int64
		want taskbarFrame
	}{
		{`{"open":null,"laps":[]}`, 0, taskbarFrame{idle, "00:00:00"}},
		{open + `{"p":0,"s":1,"e":4001}]}`, 5000, taskbarFrame{ready, "00:00:00"}},
		{open + previous + "]}", 6000000, taskbarFrame{stopped, "00:01:39"}},
		{open + previous + "," + live + "]}", 123456 + 3723999, taskbarFrame{timing, "01:02:03"}},
		{open + live + "]}", 123456 + 3724000, taskbarFrame{timing, "01:02:04"}},
		{open + live + "]}", 123456 + 360000000, taskbarFrame{timing, "100:00:00"}},
		{open + live + "]}", 0, taskbarFrame{timing, "00:00:00"}},
		{open + previous + `,{"p":0,"s":110000,"e":115500,"draft":true}]}`, 0, taskbarFrame{stopped, "00:00:05"}},
	}
	for _, c := range cases {
		got := indicatorFor([]byte(c.data)).frame(c.at)
		if got != c.want {
			t.Errorf("got %v want %v", got, c.want)
		}
		if strings.Contains(got.title(), "Private") || !strings.Contains(got.title(), "Lapdesk") {
			t.Fatal(got.title())
		}
		if got.phase == timing && !strings.HasPrefix(got.title(), got.clock) {
			t.Fatal(got.title())
		}
	}
}

func savePreview(t *testing.T, name string, im image.Image) {
	t.Helper()
	if dir := os.Getenv("PREVIEW"); dir != "" {
		sheet, err := os.Create(filepath.Join(dir, name+".png"))
		check(t, err)
		check(t, png.Encode(sheet, im))
		check(t, sheet.Close())
	}
}
func TestTaskbarPreview(t *testing.T) {
	frames := []taskbarFrame{{timing, "01:27:43"}, {stopped, "00:18:26"}, {ready, "00:00:00"}, {idle, "00:00:00"}}
	for i, f := range frames {
		for _, width := range []int{180, 220, 480} {
			img := renderPreview(f, width, 300, false)
			if img == nil || img.Bounds() != image.Rect(0, 0, width, width/2) {
				t.Fatal("Wrong preview dimensions")
			}
			buf := make([]byte, len(img.Pix))
			writeBGRA(buf, img)
			if !bytes.Equal(buf[:4], []byte{64, 53, 18, 255}) {
				t.Fatal("Wrong byte order")
			}
			white, mint := 0, 0
			for i := 0; i < len(buf); i += 4 {
				if buf[i+3] != 255 {
					t.Fatal("Transparent pixels")
				}
				if buf[i+2] > 190 {
					white++
				}
				if buf[i+1] > 170 && buf[i+2] < 180 {
					mint++
				}
			}
			if white < 100 || mint < 5 {
				t.Error("Missing logo or text")
			}
			savePreview(t, fmt.Sprintf("state%d-%d", i, width), img)
		}
	}
	long := renderPreview(taskbarFrame{timing, "100:59:59"}, 220, 110, false)
	savePreview(t, "long", long)
	a := renderPreview(frames[0], 400, 120, false)
	b := renderPreview(taskbarFrame{timing, "01:27:44"}, 400, 120, false)
	if bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("Timer did not advance")
	}
	for _, d := range [][2]int{{1, 1}, {30, 16}, {160, 68}, {200, 100}, {5000, 6000}} {
		img := renderPreview(frames[0], d[0], d[1], false)
		if img.Bounds().Dx() > d[0] || img.Bounds().Dy() > d[1] {
			t.Fatal("Thumbnail too large")
		}
	}
	if renderPreview(frames[0], 0, 0, false) != nil {
		t.Error("Invalid size accepted")
	}
	if _, _, _, alpha := color.RGBAModel.Convert(a.At(0, 0)).RGBA(); alpha != 65535 {
		t.Fatal("Transparent framing")
	}
	peek := renderPreview(frames[0], 1090, 730, true)
	if peek.Bounds() != image.Rect(0, 0, 1090, 730) {
		t.Fatal("Wrong Peek size")
	}
	savePreview(t, "peek", peek)
}

func TestIntervalSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	s, err := openStorage(dir)
	check(t, err)
	const active = `{"projects":["Research"],"profiles":[{}],"version":2,"open":0,"laps":[{"p":0,"s":12345,"draft":true}]}`
	const ended = `{"projects":["Research"],"profiles":[{}],"version":2,"open":0,"laps":[{"p":0,"s":12345,"e":712345,"draft":true}]}`
	const saved = `{"projects":["Research"],"profiles":[{}],"version":2,"open":null,"laps":[{"p":0,"s":12345,"e":712345}]}`
	check(t, s.save([]byte(active), false))
	s, err = openStorage(dir)
	check(t, err)
	verify := func(now int64, phase, digits string) {
		t.Helper()
		if got := indicatorFor([]byte(s.current())).frame(now); got.phase != phase || got.clock != digits {
			t.Fatal(got)
		}
	}
	verify(12345+80123, timing, "00:01:20")
	verify(12345+622000, timing, "00:10:22")
	if s.save([]byte("not a save"), false) == nil {
		t.Fatal("Invalid save accepted")
	}
	verify(12345+695000, timing, "00:11:35")
	check(t, s.save([]byte(ended), false))
	verify(12345+900000, stopped, "00:11:40")
	check(t, s.save([]byte(saved), false))
	verify(900000, idle, "00:00:00")
	check(t, s.save([]byte(ended), true))
	verify(1800000, stopped, "00:11:40")
}
