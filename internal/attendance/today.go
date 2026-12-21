package attendance

import (
	"fmt"
	"sort"
	"time"
)

type TodayEntry struct {
	User   User
	InTime int64
}

func nowValue() int64 {
	t := time.Now()
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC).Unix()
}

func DurationText(seconds int64) string {
	if seconds < 0 {
		seconds = 0
	}
	minutes := seconds / 60
	return fmt.Sprintf("%d:%02d", minutes/60, minutes%60)
}

func sortByInTime(list []TodayEntry) {
	sort.Slice(list, func(i, j int) bool {
		return list[i].InTime < list[j].InTime
	})
}

// 오늘 출근자와 그중 퇴근을 찍지 않은 사람을 출근 시각 순으로 돌려줌
func LoadToday(loginID, password string) (present, open []TodayEntry, now int64, err error) {
	db, err := Connect(loginID, password)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("DB 접속 실패: %w", err)
	}
	defer db.Close()

	users, err := loadUsers(db)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("사용자 조회 실패: %w", err)
	}
	byID := make(map[string]User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}

	now = nowValue()
	today := dayOf(now)

	punches, err := loadPunches(db, (today-1)*secondsPerDay, (today+1)*secondsPerDay)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("지문 기록 조회 실패: %w", err)
	}

	for userID, list := range punches {
		user, ok := byID[userID]
		if !ok {
			user = User{ID: userID, Name: userID}
		}

		var first, lastOpen int64
		for _, s := range buildShifts(list) {
			if s.InTime == 0 || dayOf(s.InTime) != today {
				continue
			}
			if first == 0 {
				first = s.InTime
			}
			if s.Status == StatusMissingOut {
				lastOpen = s.InTime
			} else {
				lastOpen = 0
			}
		}

		if first != 0 {
			present = append(present, TodayEntry{user, first})
		}
		if lastOpen != 0 {
			open = append(open, TodayEntry{user, lastOpen})
		}
	}

	sortByInTime(present)
	sortByInTime(open)
	return present, open, now, nil
}
