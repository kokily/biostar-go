package contract

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"

	"biostar-report/internal/roster"
)

func TestGenerate(t *testing.T) {
	ws := []roster.Worker{
		{UserID: 701, Name: "홍길동", Dept: "주차", Job: "주차안내", Address: "서울시 중구 1", Birth: "1980-05-01", Phone: "01012345678", Agreed: true},
		{UserID: 702, Name: "김신규", Dept: "조리", Job: "홀서빙", Address: "서울시 용산구 2", Birth: "900101", Phone: "0212345678", Agreed: false},
	}
	out := filepath.Join(t.TempDir(), "계약서.xlsx")
	if err := Generate(out, ws); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(out)
	if err != nil {
		t.Fatalf("생성 파일 열기 실패: %v", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	t.Logf("시트: %v", sheets)
	// 701(동의 O) → 메인만, 702(신규) → 메인+동의서 = 총 3시트
	if len(sheets) != 3 {
		t.Fatalf("시트 수 기대 3, 실제 %d: %v", len(sheets), sheets)
	}

	// 첫 시트 핵심 셀 확인
	check := func(sheet, cell, want string) {
		got, _ := f.GetCellValue(sheet, cell)
		if got != want {
			t.Errorf("%s!%s = %q, want %q", sheet, cell, got, want)
		}
	}
	check(sheets[0], "M2", "홍길동")
	check(sheets[0], "L7", "주차")
	check(sheets[0], "F8", "주차안내")
	check(sheets[0], "F39", "서울시 중구 1")
	check(sheets[0], "S40", "010-1234-5678")
}
