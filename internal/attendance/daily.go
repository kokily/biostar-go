package attendance

import (
	"fmt"
	"strconv"
)

// 일용직은 ID 700번부터 시작
const dailyIDStart = 700

// 일용직 부서 (2단계에서 사용)
const (
	DeptParking = "주차 일용직"
	DeptBanquet = "연회 일용직"
	DeptKitchen = "조리 일용직"
	DeptFront   = "프론트 일용직"
)

// isDaily는 ID가 일용직(700번 이상) 확인
func isDaily(id string) bool {
	n, err := strconv.Atoi(id)

	if err != nil {
		return false
	}

	return n >= dailyIDStart
}

// employeesOnly는 정규직
func employeesOnly(users []User) []User {
	out := make([]User, 0, len(users))

	for _, u := range users {
		if !isDaily(u.ID) {
			out = append(out, u)
		}
	}

	return out
}

// 출근부 한 줄 (사번 + 부서 + 이름 + 출근 + 퇴근)
type DailyRow struct {
	UserID string
	Dept   string
	Name   string
	In     string
	Out    string
}

// 하루 기록에서 첫 출근·마지막 퇴근 시각
func firstInLastOut(punches []Punch) (in, out int64) {
	for _, p := range punches {
		if p.Event == tnaIn {
			if in == 0 || p.Time < in {
				in = p.Time
			}
		} else if p.Event == tnaOut {
			if p.Time > out {
				out = p.Time
			}
		}
	}
	return
}

// 선택한 하루의 일용직(700+)을 부서순으로 반환 (그날 출근 기록이 있는 사람만)
func LoadDaily(loginID, password string, day int64) ([]DailyRow, error) {
	db, err := Connect(loginID, password)
	if err != nil {
		return nil, fmt.Errorf("DB 접속 실패: %w", err)
	}
	defer db.Close()

	users, err := loadUsers(db)
	if err != nil {
		return nil, fmt.Errorf("사용자 조회 실패: %w", err)
	}

	from := day * secondsPerDay
	to := (day + 1) * secondsPerDay
	punches, err := loadPunches(db, from, to)
	if err != nil {
		return nil, fmt.Errorf("지문 기록 조회 실패: %w", err)
	}

	var rows []DailyRow
	for _, u := range users {
		if !isDaily(u.ID) {
			continue
		}
		in, out := firstInLastOut(punches[u.ID])
		if in == 0 && out == 0 {
			continue // 그날 기록 없는 사람은 제외
		}
		rows = append(rows, DailyRow{
			UserID: u.ID,
			Dept:   u.Department,
			Name:   u.Name,
			In:     TimeText(in),
			Out:    TimeText(out),
		})
	}
	return rows, nil
}

// BioStar에 등록된 700+ 사용자 전체 (사번·이름·부서)
func DailyUsers(loginID, password string) ([]User, error) {
	db, err := Connect(loginID, password)
	if err != nil {
		return nil, fmt.Errorf("DB 접속 실패: %w", err)
	}
	defer db.Close()

	users, err := loadUsers(db)
	if err != nil {
		return nil, fmt.Errorf("사용자 조회 실패: %w", err)
	}

	var out []User
	for _, u := range users {
		if isDaily(u.ID) {
			out = append(out, u)
		}
	}
	return out, nil
}
