package attendance

type User struct {
	ID         string
	Name       string
	Department string
}

type Punch struct {
	Time  int64 // nDateTime
	Event int   // nTNAEvent: 0 출근, 1 퇴근
}

type Event struct {
	LogIdn   int64 // nEventLogIdn: 새 기록인지 판단하는 번호
	Time     int64
	ReaderID int64
	Reader   string
	Name     string // 이벤트 이름
	TNA      int
	UserID   string // 릴레이 기록이면 빈 문자열
	UserName string
}
