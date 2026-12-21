package attendance

import "strconv"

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
