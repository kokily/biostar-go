package attendance

import (
	"fmt"
	"time"
)

const (
	tnaIn             = 0         // 출근 버튼
	tnaOut            = 1         // 퇴근 버튼
	maxShiftSeconds   = 26 * 3600 // 근무 길이 상한 (당직 24시간 + 여유)
	duplicateSeconds  = 60 * 60   // 이 시간 안의 같은 버튼은 중복
	correctionSeconds = 10 * 60   // 출근 뒤 이 시간 안에 퇴근을 찍으면 출근은 잘못 누른 것
	secondsPerDay     = 86400
)

type ShiftStatus int

const (
	StatusNormal ShiftStatus = iota
	StatusMissingOut
	StatusMissingIn
)

// 근무 한 건 (출근 + 퇴근). 없는 쪽의 시간은 0
type Shift struct {
	InTime  int64
	OutTime int64
	Status  ShiftStatus
}

// 보고서 한 줄
type Row struct {
	Date   string
	User   User
	In     string
	Out    string
	Work   string
	Status string
}

type dayKey struct {
	userID string
	day    int64
}

// punches는 한 사용자의 시간순 기록이어야 함
func buildShifts(punches []Punch) []Shift {
	var shifts []Shift
	var open *Punch
	var prev *Punch

	for i := range punches {
		p := &punches[i]

		if p.Event == tnaIn && i+1 < len(punches) {
			next := punches[i+1]
			if next.Event == tnaOut && next.Time-p.Time <= correctionSeconds {
				continue
			}
		}

		if prev != nil && prev.Event == p.Event && p.Time-prev.Time < duplicateSeconds {
			if p.Event == tnaOut {
				shifts[len(shifts)-1].OutTime = p.Time
			}
			prev = p
			continue
		}
		prev = p

		if p.Event == tnaIn {
			if open != nil {
				shifts = append(shifts, Shift{open.Time, 0, StatusMissingOut})
			}
			open = p
		} else if open != nil && p.Time-open.Time <= maxShiftSeconds {
			shifts = append(shifts, Shift{open.Time, p.Time, StatusNormal})
			open = nil
		} else {
			if open != nil {
				shifts = append(shifts, Shift{open.Time, 0, StatusMissingOut})
				open = nil
			}
			shifts = append(shifts, Shift{0, p.Time, StatusMissingIn})
		}
	}

	if open != nil {
		shifts = append(shifts, Shift{open.Time, 0, StatusMissingOut})
	}
	return shifts
}

func dayOf(t int64) int64 {
	return t / secondsPerDay
}

func DateText(day int64) string {
	return time.Unix(day*secondsPerDay, 0).UTC().Format("2006-01-02")
}

func TimeText(t int64) string {
	if t == 0 {
		return ""
	}
	return time.Unix(t, 0).UTC().Format("15:04")
}

// 달력에서 고른 날짜(현지 Y/M/D)를 보고서가 쓰는 날짜 번호로 바꿈
func PickedDay(t time.Time) int64 {
	return dayOf(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix())
}

func (s Shift) day() int64 {
	if s.InTime != 0 {
		return dayOf(s.InTime)
	}
	return dayOf(s.OutTime)
}

func (s Shift) isOvernight() bool {
	return s.Status == StatusNormal && dayOf(s.InTime) != dayOf(s.OutTime)
}

func (s Shift) outText() string {
	if s.OutTime == 0 {
		return ""
	}
	if s.isOvernight() {
		return "0:00"
	}
	return TimeText(s.OutTime)
}

func (s Shift) workText() string {
	if s.Status != StatusNormal {
		return ""
	}
	if s.isOvernight() {
		return "24:00"
	}
	minutes := (s.OutTime - s.InTime) / 60
	return fmt.Sprintf("%d:%02d", minutes/60, minutes%60)
}

func (s Shift) statusText() string {
	switch {
	case s.Status == StatusMissingOut:
		return "퇴근 누락"
	case s.Status == StatusMissingIn:
		return "출근 누락"
	case s.isOvernight():
		return "당직"
	}
	return "정상"
}

func needsButtonCheck(dayShifts []Shift) bool {
	if len(dayShifts) < 2 {
		return false
	}
	hasMissing := false
	for _, s := range dayShifts {
		if s.isOvernight() {
			return false
		}
		if s.Status != StatusNormal {
			hasMissing = true
		}
	}
	return hasMissing
}

func firstTime(dayShifts []Shift) int64 {
	var first int64
	for _, s := range dayShifts {
		for _, t := range []int64{s.InTime, s.OutTime} {
			if t != 0 && (first == 0 || t < first) {
				first = t
			}
		}
	}
	return first
}

func lastTime(dayShifts []Shift) int64 {
	var last int64
	for _, s := range dayShifts {
		for _, t := range []int64{s.InTime, s.OutTime} {
			if t > last {
				last = t
			}
		}
	}
	return last
}

func buildReport(users []User, punches map[string][]Punch, startDay, endDay int64) []Row {
	shiftsByDay := make(map[dayKey][]Shift)
	dutyEndTimes := make(map[dayKey]int64)

	for userID, list := range punches {
		for _, s := range buildShifts(list) {
			key := dayKey{userID, s.day()}
			shiftsByDay[key] = append(shiftsByDay[key], s)
			if s.isOvernight() {
				dutyEndTimes[dayKey{userID, dayOf(s.OutTime)}] = s.OutTime
			}
		}
	}

	var rows []Row
	for day := startDay; day <= endDay; day++ {
		date := DateText(day)
		for _, user := range users {
			key := dayKey{user.ID, day}
			dayShifts, found := shiftsByDay[key]
			dutyEnd, wasOnDuty := dutyEndTimes[key]

			switch {
			case found && needsButtonCheck(dayShifts):
				rows = append(rows, Row{date, user, TimeText(firstTime(dayShifts)),
					TimeText(lastTime(dayShifts)), "", "버튼 확인 필요"})
			case found:
				for _, s := range dayShifts {
					rows = append(rows, Row{date, user, TimeText(s.InTime),
						s.outText(), s.workText(), s.statusText()})
				}
			case wasOnDuty:
				rows = append(rows, Row{date, user, "0:00", TimeText(dutyEnd), "0:00", "전일 당직"})
			default:
				rows = append(rows, Row{date, user, "0:00", "0:00", "0:00", "미출근"})
			}
		}
	}
	return rows
}
