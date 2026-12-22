// Package contract 는 일용직 근로계약서/동의서 xlsx 템플릿을
// 명단 데이터로 채워, 한 파일에 여러 명을 한 명당 한 페이지씩 생성한다.
//
// 서식(병합셀·직인 이미지·페이지 설정)을 100% 보존하기 위해
// 템플릿 xlsx(zip)를 직접 가공한다. #REF! 로 비어 있던 입력 셀만
// 인라인 문자열로 교체한다.
package contract

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"biostar-report/internal/roster"
)

//go:embed template.xlsx
var templateXLSX []byte

// 템플릿 시트 이름
const (
	mainSheetName    = "메인인쇄"
	consentSheetName = "동의서"
	wageSheetName    = "업무별 임금" // 사용 안 함(출력에서 제외)
)

// Generate 는 workers 전원의 계약서를 path(.xlsx)로 만든다.
// 동의(Agreed)가 false 인 사람은 동의서도 함께 출력한다.
func Generate(path string, workers []roster.Worker) error {
	if len(workers) == 0 {
		return fmt.Errorf("출력할 대상이 없습니다")
	}
	zr, err := zip.NewReader(bytes.NewReader(templateXLSX), int64(len(templateXLSX)))
	if err != nil {
		return err
	}

	// 템플릿 원본 파트 수집
	parts := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return err
		}
		b := new(bytes.Buffer)
		if _, err := b.ReadFrom(rc); err != nil {
			rc.Close()
			return err
		}
		rc.Close()
		parts[f.Name] = b.Bytes()
	}

	mainTmpl := string(parts["xl/worksheets/sheet1.xml"])
	consentTmpl := string(parts["xl/worksheets/sheet2.xml"])
	drawingXML := parts["xl/drawings/drawing0.xml"]
	drawingRels := parts["xl/drawings/_rels/drawing0.xml.rels"]
	if mainTmpl == "" || consentTmpl == "" {
		return fmt.Errorf("템플릿 시트를 찾을 수 없습니다")
	}
	// 복사본이 서로 그룹 선택되지 않도록 tabSelected 제거
	mainTmpl = strings.ReplaceAll(mainTmpl, ` tabSelected="1"`, "")
	consentTmpl = strings.ReplaceAll(consentTmpl, ` tabSelected="1"`, "")

	now := time.Now()
	y := fmt.Sprintf("%d년", now.Year())
	m := fmt.Sprintf("%d월", int(now.Month()))
	d := fmt.Sprintf("%d일", now.Day())
	writeDate := fmt.Sprintf("%d. %d. %d.", now.Year(), int(now.Month()), now.Day())
	consentDate := fmt.Sprintf("%d년  %02d월  %02d일", now.Year(), int(now.Month()), now.Day())

	// 새 zip 조립
	outBuf := new(bytes.Buffer)
	zw := zip.NewWriter(outBuf)

	// 재생성하지 않고 그대로 통과시킬 파트
	passthrough := func(name string) bool {
		switch {
		case name == "[Content_Types].xml",
			name == "xl/workbook.xml",
			name == "xl/_rels/workbook.xml.rels",
			name == "docProps/app.xml":
			return false
		case strings.HasPrefix(name, "xl/worksheets/"),
			strings.HasPrefix(name, "xl/drawings/"):
			return false
		}
		return true
	}
	for name, b := range parts {
		if !passthrough(name) {
			continue
		}
		if err := writeZip(zw, name, b); err != nil {
			return err
		}
	}

	// 시트/관계/콘텐츠타입 조립
	type sheetMeta struct {
		file      string // 예: worksheets/sheet1.xml
		name      string // 탭 이름
		printRows string // "41" or "33"
		isMain    bool
	}
	var sheets []sheetMeta
	seen := map[string]bool{}
	uniqName := func(base string) string {
		n := trimSheetName(base)
		out := n
		for i := 2; seen[out]; i++ {
			suffix := fmt.Sprintf("(%d)", i)
			out = trimSheetName(n[:min(len(n), 31-len(suffix))] + suffix)
		}
		seen[out] = true
		return out
	}

	idx := 0 // worksheet 파일 번호
	for _, wk := range workers {
		// ---- 메인 계약서 ----
		idx++
		mi := idx
		ms := fillMain(mainTmpl, wk, y, m, d, writeDate)
		msFile := fmt.Sprintf("worksheets/sheet%d.xml", mi)
		if err := writeZip(zw, "xl/"+msFile, []byte(ms)); err != nil {
			return err
		}
		// 메인 시트 rels → 자기 drawing
		relsPath := fmt.Sprintf("xl/worksheets/_rels/sheet%d.xml.rels", mi)
		rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing` + fmt.Sprintf("%d", mi) + `.xml"/></Relationships>`
		if err := writeZip(zw, relsPath, []byte(rels)); err != nil {
			return err
		}
		// drawing + drawing rels (직인 이미지 공유)
		if err := writeZip(zw, fmt.Sprintf("xl/drawings/drawing%d.xml", mi), drawingXML); err != nil {
			return err
		}
		if err := writeZip(zw, fmt.Sprintf("xl/drawings/_rels/drawing%d.xml.rels", mi), drawingRels); err != nil {
			return err
		}
		sheets = append(sheets, sheetMeta{msFile, uniqName(fmt.Sprintf("%d %s", wk.UserID, wk.Name)), "41", true})

		// ---- 동의서(신규만) ----
		if !wk.Agreed {
			idx++
			ci := idx
			cs := fillConsent(consentTmpl, consentDate)
			csFile := fmt.Sprintf("worksheets/sheet%d.xml", ci)
			if err := writeZip(zw, "xl/"+csFile, []byte(cs)); err != nil {
				return err
			}
			sheets = append(sheets, sheetMeta{csFile, uniqName(fmt.Sprintf("%d 동의서", wk.UserID)), "33", false})
		}
	}

	// workbook.xml
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>`)
	sb.WriteString(`<x:workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:x="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><x:sheets>`)
	for i, s := range sheets {
		fmt.Fprintf(&sb, `<x:sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEsc(s.name), i+1, i+4)
	}
	sb.WriteString(`</x:sheets><x:definedNames>`)
	for i, s := range sheets {
		fmt.Fprintf(&sb, `<x:definedName name="_xlnm.Print_Area" localSheetId="%d">'%s'!$A$1:$Z$%s</x:definedName>`,
			i, sheetRefEsc(s.name), s.printRows)
	}
	sb.WriteString(`</x:definedNames></x:workbook>`)
	if err := writeZip(zw, "xl/workbook.xml", []byte(sb.String())); err != nil {
		return err
	}

	// workbook.xml.rels
	var rb strings.Builder
	rb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes" ?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	rb.WriteString(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>`)
	rb.WriteString(`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	rb.WriteString(`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>`)
	for i, s := range sheets {
		fmt.Fprintf(&rb, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="%s"/>`, i+4, s.file)
	}
	rb.WriteString(`</Relationships>`)
	if err := writeZip(zw, "xl/_rels/workbook.xml.rels", []byte(rb.String())); err != nil {
		return err
	}

	// [Content_Types].xml
	var cb strings.Builder
	cb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes" ?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	cb.WriteString(`<Default Extension="png" ContentType="image/png"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>`)
	cb.WriteString(`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>`)
	cb.WriteString(`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>`)
	cb.WriteString(`<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>`)
	cb.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	cb.WriteString(`<Override PartName="/xl/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`)
	cb.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	for _, s := range sheets {
		fmt.Fprintf(&cb, `<Override PartName="/xl/%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, s.file)
		if s.isMain {
			// 메인 파일 번호 = sheetN → drawingN
			n := strings.TrimSuffix(strings.TrimPrefix(s.file, "worksheets/sheet"), ".xml")
			fmt.Fprintf(&cb, `<Override PartName="/xl/drawings/drawing%s.xml" ContentType="application/vnd.openxmlformats-officedocument.drawing+xml"/>`, n)
		}
	}
	cb.WriteString(`</Types>`)
	if err := writeZip(zw, "[Content_Types].xml", []byte(cb.String())); err != nil {
		return err
	}

	// docProps/app.xml (실제 시트 목록으로 재생성 → 복구 경고 방지)
	var ab strings.Builder
	ab.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes" ?><ep:Properties xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes" xmlns:ep="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><ep:Application>Cell</ep:Application><ep:TitlesOfParts>`)
	fmt.Fprintf(&ab, `<vt:vector size="%d" baseType="lpstr">`, len(sheets))
	for _, s := range sheets {
		fmt.Fprintf(&ab, `<vt:lpstr>%s</vt:lpstr>`, xmlEsc(s.name))
	}
	ab.WriteString(`</vt:vector></ep:TitlesOfParts></ep:Properties>`)
	if err := writeZip(zw, "docProps/app.xml", []byte(ab.String())); err != nil {
		return err
	}

	if err := zw.Close(); err != nil {
		return err
	}
	return writeFile(path, outBuf.Bytes())
}

// ── 셀 채우기 ──────────────────────────────────────────────

func fillMain(tmpl string, wk roster.Worker, y, m, d, writeDate string) string {
	s := tmpl
	s = setCell(s, "M2", wk.Name, false)
	s = setCell(s, "G5", y, false)
	s = setCell(s, "J5", m, false)
	s = setCell(s, "L5", d, false)
	s = setCell(s, "P5", y, false)
	s = setCell(s, "S5", m, false)
	s = setCell(s, "U5", d, false)
	s = setCell(s, "L7", wk.Dept, false)
	s = setCell(s, "F8", wk.Job, false)
	s = setCell(s, "I24", "", false) // 임금: 수기
	s = setCell(s, "A32", writeDate, false)
	s = setCell(s, "F39", wk.Address, false)
	s = setCell(s, "G40", " "+formatBirth(wk.Birth), true)
	s = setCell(s, "S40", formatPhone(wk.Phone), false)
	s = setCell(s, "F41", " "+wk.Name, true)
	return s
}

func fillConsent(tmpl, date string) string {
	return setCell(tmpl, "O30", date, false)
}

var cellRe = map[string]*regexp.Regexp{}

// setCell 은 ref 셀을 value(인라인 문자열)로 교체한다. value 가 빈 문자열이면 셀을 비운다.
func setCell(xml, ref, value string, preserveSpace bool) string {
	re, ok := cellRe[ref]
	if !ok {
		re = regexp.MustCompile(`<x:c r="` + regexp.QuoteMeta(ref) + `" s="(\d+)"[^>]*?>.*?</x:c>`)
		cellRe[ref] = re
	}
	loc := re.FindStringSubmatchIndex(xml)
	if loc == nil {
		return xml // 해당 셀 없음(안전)
	}
	style := xml[loc[2]:loc[3]]
	var repl string
	if strings.TrimSpace(value) == "" {
		repl = fmt.Sprintf(`<x:c r="%s" s="%s"/>`, ref, style)
	} else {
		sp := ""
		if preserveSpace {
			sp = ` xml:space="preserve"`
		}
		repl = fmt.Sprintf(`<x:c r="%s" s="%s" t="inlineStr"><x:is><x:t%s>%s</x:t></x:is></x:c>`,
			ref, style, sp, xmlEsc(value))
	}
	return xml[:loc[0]] + repl + xml[loc[1]:]
}

// ── 유틸 ───────────────────────────────────────────────────

// 생년월일 표시용 (19830219 → 1983-02-19)
func formatBirth(s string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	switch len(d) {
	case 8:
		return d[0:4] + "-" + d[4:6] + "-" + d[6:8]
	case 6:
		c := "19"
		if d[0:2] < "31" {
			c = "20"
		}
		return c + d[0:2] + "-" + d[2:4] + "-" + d[4:6]
	}
	return s
}

func formatPhone(p string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, p)
	switch len(digits) {
	case 11:
		return digits[:3] + "-" + digits[3:7] + "-" + digits[7:]
	case 10:
		return digits[:3] + "-" + digits[3:6] + "-" + digits[6:]
	}
	return p
}

func xmlEsc(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// 시트 이름에 쓸 수 없는 문자 제거 + 31자 제한
func trimSheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ':', '\\', '/', '?', '*', '[', ']':
			return '_'
		}
		return r
	}, s)
	// 31자(룬 기준) 제한
	rs := []rune(s)
	if len(rs) > 31 {
		rs = rs[:31]
	}
	return string(rs)
}

// definedName 안의 시트 참조에서 작은따옴표 이스케이프
func sheetRefEsc(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func writeZip(zw *zip.Writer, name string, b []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func writeFile(path string, b []byte) error {
	return os.WriteFile(path, b, 0644)
}
