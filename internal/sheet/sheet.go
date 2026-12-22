package sheet

import (
	"encoding/csv"
	"os"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/transform"

	"biostar-report/internal/roster"
)

// ─────────────────────────────────────────────
//  1. 명단 엑셀 읽기 (업로드)
//     헤더: 사번·성명·부서·업무내용·주소·생년월일·전화번호
//     반환: 저장할 목록, 사번 없어 건너뛴 사람 이름들
//
// ─────────────────────────────────────────────
func ReadRoster(path string) ([]roster.Worker, []string, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	rows, err := f.GetRows(f.GetSheetName(0))
	if err != nil {
		return nil, nil, err
	}
	if len(rows) < 2 {
		return nil, nil, nil
	}

	idx := map[string]int{}
	for c, h := range rows[0] {
		h = strings.TrimSpace(h)
		switch {
		case strings.Contains(h, "사번") || strings.Contains(h, "ID"):
			idx["id"] = c
		case strings.Contains(h, "성명") || strings.Contains(h, "이름"):
			idx["name"] = c
		case strings.Contains(h, "부서"):
			idx["dept"] = c
		case strings.Contains(h, "업무"):
			idx["job"] = c
		case strings.Contains(h, "주소"):
			idx["addr"] = c
		case strings.Contains(h, "생년"):
			idx["birth"] = c
		case strings.Contains(h, "전화") || strings.Contains(h, "연락"):
			idx["phone"] = c
		}
	}

	var out []roster.Worker
	var skipped []string
	for _, row := range rows[1:] {
		get := func(k string) string {
			c, ok := idx[k]
			if !ok || c >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[c])
		}
		name := get("name")
		if name == "" && get("id") == "" {
			continue // 완전히 빈 줄
		}
		id, err := strconv.Atoi(get("id"))
		if err != nil || id < 700 {
			skipped = append(skipped, name)
			continue
		}
		out = append(out, roster.Worker{
			UserID:  id,
			Name:    name,
			Dept:    get("dept"),
			Job:     get("job"),
			Address: get("addr"),
			Birth:   get("birth"),
			Phone:   get("phone"),
		})
	}
	return out, skipped, nil
}

// ─────────────────────────────────────────────
//
//	1-b. 명단 업로드용 빈 양식(xlsx) 생성
//	     헤더 글자는 ReadRoster가 인식하는 키워드와 일치해야 함.
//	     예시 행의 사번은 "예시"(숫자 아님)라 업로드해도 자동으로 건너뜀.
//
// ─────────────────────────────────────────────
func WriteRosterTemplate(path string) error {
	f := excelize.NewFile()
	defer f.Close()
	sh := f.GetSheetName(0)
	f.SetSheetName(sh, "명단")
	sh = "명단"

	headers := []string{"사번", "성명", "부서", "업무내용", "주소", "생년월일", "전화번호"}
	cols := []string{"A", "B", "C", "D", "E", "F", "G"}
	for i, h := range headers {
		f.SetCellValue(sh, cols[i]+"1", h)
	}

	// 안내용 예시 행 (사번="예시" → 업로드 시 자동 제외)
	example := []string{"예시", "홍길동", "주차", "주차안내", "서울시 중구 세종대로 110", "900101", "010-1234-5678"}
	for i, v := range example {
		f.SetCellValue(sh, cols[i]+"2", v)
	}

	// 열 너비
	widths := map[string]float64{"A": 10, "B": 12, "C": 10, "D": 16, "E": 40, "F": 12, "G": 16}
	for c, w := range widths {
		f.SetColWidth(sh, c, c, w)
	}

	// 헤더 굵게 + 연회색 배경
	if style, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E8E8E8"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	}); err == nil {
		f.SetCellStyle(sh, "A1", "G1", style)
	}

	// 머리글 고정
	f.SetPanes(sh, &excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
		Selection:   []excelize.Selection{{SQRef: "A2", ActiveCell: "A2", Pane: "bottomLeft"}},
	})

	return f.SaveAs(path)
}

// ─────────────────────────────────────────────
// 2) BioStar 가져오기 CSV 생성 (cp949, 20열)
// ─────────────────────────────────────────────
var biostarHeader = []string{
	"사용자 ID", "이름", "부서", "Email", "전화번호", "시작일", "만료일",
	"관리자 권한", "인증 모드", "지문 개수", "출입그룹1", "출입그룹2", "출입그룹3",
	"출입그룹4", "카드 번호", "항시통과", "직급", "핸드폰번호", "성별", "생일",
}

func ExportBioStarImport(path string, workers []roster.Worker) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(transform.NewWriter(f, korean.EUCKR.NewEncoder())) // CP949
	w.UseCRLF = true                                                      // Windows(BioStar) 호환: 줄바꿈 CRLF
	if err := w.Write(biostarHeader); err != nil {
		return err
	}
	for _, wk := range workers {
		row := []string{
			strconv.Itoa(wk.UserID), // 사용자 ID
			wk.Name,                 // 이름
			deptToBioStar(wk.Dept),  // 부서 (짧은 형태 → "○○ 일용직")
			"",                      // Email
			"",                      // 전화번호
			"1970-01-01 00:00:00",   // 시작일
			"2030-12-31 00:00:00",   // 만료일
			"일반",                    // 관리자 권한
			"장치설정을 따름",              // 인증 모드
			"0",                     // 지문 개수
			"전체 출입",                 // 출입그룹1
			"", "", "",              // 출입그룹2~4
			"",                    // 카드 번호
			"N",                   // 항시통과
			"손님",                  // 직급
			"",                    // 핸드폰번호
			"",                    // 성별 (명단에 없음 → 비움)
			birthToDate(wk.Birth), // 생일
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// 명단 부서(짧은 형태) → BioStar 부서명
//
//	"주차" → "주차 일용직", 이미 "일용직"이 붙어 있으면 그대로.
func deptToBioStar(d string) string {
	d = strings.TrimSpace(d)
	if d == "" {
		return ""
	}
	if strings.Contains(d, "일용직") {
		return d
	}
	return d + " 일용직"
}

// 생년월일 문자열 → BioStar 생일(YYYY-MM-DD)
func birthToDate(s string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	switch len(d) {
	case 8: // YYYYMMDD
		return d[0:4] + "-" + d[4:6] + "-" + d[6:8]
	case 6: // YYMMDD (31~99 → 19xx, 00~30 → 20xx)
		c := "19"
		if d[0:2] < "31" {
			c = "20"
		}
		return c + d[0:2] + "-" + d[2:4] + "-" + d[4:6]
	}
	return ""
}
