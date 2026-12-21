package attendance

import (
	"fmt"
	"sort"
	"strings"
)

// 보고서를 저장하고 상태별 건수를 돌려줌 (정규직원만 — 일용직 700번대 제외)
func GenerateReport(loginID, password string, startDay, endDay int64, path string) (string, error) {
	db, err := Connect(loginID, password)
	if err != nil {
		return "", fmt.Errorf("DB 접속 실패: %w", err)
	}
	defer db.Close()

	users, err := loadUsers(db)
	if err != nil {
		return "", fmt.Errorf("사용자 조회 실패: %w", err)
	}
	users = employeesOnly(users) // 직원 근태: 일용직(700번대) 제외

	from := (startDay - 1) * secondsPerDay
	to := (endDay + 2) * secondsPerDay

	punches, err := loadPunches(db, from, to)
	if err != nil {
		return "", fmt.Errorf("지문 기록 조회 실패: %w", err)
	}

	rows := buildReport(users, punches, startDay, endDay)
	if err := writeCSV(path, rows); err != nil {
		return "", fmt.Errorf("파일 저장 실패: %w", err)
	}

	counts := make(map[string]int)
	for _, row := range rows {
		counts[row.Status]++
	}

	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)

	var summary strings.Builder
	summary.WriteString("저장했습니다.\n\n")
	for _, name := range names {
		fmt.Fprintf(&summary, "%s: %d\n", name, counts[name])
	}
	return summary.String(), nil
}
