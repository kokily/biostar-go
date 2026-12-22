package dailyform

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed template.hwpx
var templateBytes []byte

// 한 사람의 하루 기록
type Worker struct {
	Name   string
	Birth  string // 생년월일 (예: 1983-02-19), 없으면 ""
	In     string // "09:02" 또는 ""
	Out    string
	Status string // "신규" / "기존", 없으면 ""
}

// 양식 내 표 순서 = 페이지 순서
var pageOrder = []string{"조리", "연회", "주차", "프론트", "폐백"}

var (
	reRun  = regexp.MustCompile(`<hp:run charPrIDRef="\d+"/>`)
	reTc   = regexp.MustCompile(`(?s)<hp:tc\b.*?</hp:tc>`)
	reAddr = regexp.MustCompile(`colAddr="(\d+)" rowAddr="(\d+)"`)
	reTbl6 = regexp.MustCompile(`(?s)<hp:tbl\b[^>]*colCnt="6"[^>]*>.*?</hp:tbl>`)
)

var weekdays = []string{"일", "월", "화", "수", "목", "금", "토"}

func esc(v string) string {
	v = strings.ReplaceAll(v, "&", "&amp;")
	v = strings.ReplaceAll(v, "<", "&lt;")
	v = strings.ReplaceAll(v, ">", "&gt;")
	return v
}

// 셀의 첫 빈 run에 글자만 삽입 (셀 서식 유지)
func fillCell(tc, value string) string {
	loc := reRun.FindStringIndex(tc)
	if loc == nil {
		return tc
	}
	open := strings.TrimSuffix(tc[loc[0]:loc[1]], "/>")
	repl := open + "><hp:t>" + esc(value) + "</hp:t></hp:run>"
	return tc[:loc[0]] + repl + tc[loc[1]:]
}

func fillTable(tbl string, workers []Worker) string {
	return reTc.ReplaceAllStringFunc(tbl, func(tc string) string {
		m := reAddr.FindStringSubmatch(tc)
		if m == nil {
			return tc
		}
		row, _ := strconv.Atoi(m[2])
		idx := row - 2 // 데이터는 rowAddr 2부터 (순번 1)
		if idx < 0 || idx >= len(workers) {
			return tc
		}
		w := workers[idx]
		switch m[1] {
		case "1":
			return fillCell(tc, w.Name)
		case "2":
			return fillCell(tc, w.Birth)
		case "3":
			return fillCell(tc, w.In)
		case "4":
			return fillCell(tc, w.Out)
		case "5":
			return fillCell(tc, w.Status)
		}
		return tc
	})
}

// 양식을 채워 outPath에 .hwpx로 저장
func Fill(day time.Time, byPage map[string][]Worker, outPath string) error {
	zr, err := zip.NewReader(bytes.NewReader(templateBytes), int64(len(templateBytes)))
	if err != nil {
		return err
	}

	var sec string
	for _, f := range zr.File {
		if f.Name == "Contents/section0.xml" {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
			sec = string(b)
			break
		}
	}
	if sec == "" {
		return fmt.Errorf("section0.xml을 찾을 수 없습니다")
	}

	// 날짜 (모든 페이지 동일)
	dateText := fmt.Sprintf("'%02d. %d. %d.", day.Year()%100, int(day.Month()), day.Day())
	sec = strings.ReplaceAll(sec, "'26.   .   .", dateText)
	sec = strings.ReplaceAll(sec, "(   요일)", "("+weekdays[int(day.Weekday())]+"요일)")

	// 부서별 표 채우기 (앞 5개만, 6번째 이후 무시)
	locs := reTbl6.FindAllStringIndex(sec, -1)
	var b strings.Builder
	last := 0
	for k, loc := range locs {
		b.WriteString(sec[last:loc[0]])
		if k < len(pageOrder) {
			b.WriteString(fillTable(sec[loc[0]:loc[1]], byPage[pageOrder[k]]))
		} else {
			b.WriteString(sec[loc[0]:loc[1]])
		}
		last = loc[1]
	}
	b.WriteString(sec[last:])
	newSec := []byte(b.String())

	// zip 재작성 (순서·압축방식 유지, mimetype 먼저·무압축)
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return err
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if f.Name == "Contents/section0.xml" {
			content = newSec
		}
		hdr := &zip.FileHeader{Name: f.Name, Method: f.Method}
		hdr.Modified = f.Modified
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		if _, err := w.Write(content); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(outPath, out.Bytes(), 0644)
}
