package roster

import (
	"database/sql"
	"fmt"
	"net/url"
	"time"

	_ "github.com/microsoft/go-mssqldb"

	"biostar-report/internal/attendance"
)

const dbName = "DailyWorker" // BioStar와 분리된 전용 DB

// 일용직 명단 한 명 (기본정보만)
type Worker struct {
	UserID  int
	Name    string
	Birth   string // 생년월일
	Address string
	Phone   string
	Dept    string
	Job     string // 업무내용
	RegDate time.Time
	Agreed  bool
}

// FormatPhone: 숫자만 입력해도 하이픈을 자동으로 넣어준다.
// 11자리(010-1234-5678) / 10자리(011-123-4567 또는 02-123-4567)만 변환,
// 그 외(숫자 아님·자릿수 다름)는 원본을 그대로 돌려준다.
func FormatPhone(s string) string {
	var d []rune
	for _, r := range s {
		if r >= '0' && r <= '9' {
			d = append(d, r)
		}
	}
	n := string(d)
	switch len(n) {
	case 11:
		return n[:3] + "-" + n[3:7] + "-" + n[7:]
	case 10:
		if n[:2] == "02" { // 서울 지역번호
			return n[:2] + "-" + n[2:6] + "-" + n[6:]
		}
		return n[:3] + "-" + n[3:6] + "-" + n[6:]
	}
	return s
}

func dial(login, password, database string) (*sql.DB, error) {
	q := url.Values{}
	q.Set("database", database)
	q.Set("encrypt", "true")
	q.Set("TrustServerCertificate", "true")
	u := url.URL{
		Scheme:   "sqlserver",
		User:     url.UserPassword(login, password),
		Host:     attendance.ServerIP(),
		Path:     attendance.ServerInstance(),
		RawQuery: q.Encode(),
	}
	db, err := sql.Open("sqlserver", u.String())
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// 전용 DB에 접속
func Connect(login, password string) (*sql.DB, error) {
	return dial(login, password, dbName)
}

// 최초 1회: DB와 테이블이 없으면 생성 (로그인에 DB 생성 권한 필요)
func EnsureSchema(login, password string) error {
	master, err := dial(login, password, "master")
	if err != nil {
		return fmt.Errorf("서버 접속 실패: %w", err)
	}
	_, err = master.Exec("IF DB_ID('" + dbName + "') IS NULL CREATE DATABASE [" + dbName + "]")
	master.Close()
	if err != nil {
		return fmt.Errorf("DB 생성 실패(권한 확인 필요): %w", err)
	}

	db, err := dial(login, password, dbName)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(`
IF OBJECT_ID('dbo.TB_DAILY_WORKER') IS NULL
CREATE TABLE dbo.TB_DAILY_WORKER (
  user_id  INT NOT NULL PRIMARY KEY,
  name     NVARCHAR(50)  NULL,
  birth    NVARCHAR(20)  NULL,
  address  NVARCHAR(200) NULL,
  phone    NVARCHAR(30)  NULL,
  dept     NVARCHAR(50)  NULL,
  job      NVARCHAR(100) NULL,
  reg_date DATE NULL,
  agreed   BIT NOT NULL CONSTRAINT DF_TDW_agreed DEFAULT 0
)`)
	if err != nil {
		return fmt.Errorf("테이블 생성 실패: %w", err)
	}
	return nil
}

// 추가 또는 갱신 (user_id 기준)
func Save(db *sql.DB, w Worker) error {
	_, err := db.Exec(`
MERGE dbo.TB_DAILY_WORKER AS t
USING (SELECT @p1 AS user_id) AS s ON t.user_id = s.user_id
WHEN MATCHED THEN
  UPDATE SET name=@p2, birth=@p3, address=@p4, phone=@p5, dept=@p6, job=@p7
WHEN NOT MATCHED THEN
  INSERT (user_id,name,birth,address,phone,dept,job,reg_date,agreed)
  VALUES (@p1,@p2,@p3,@p4,@p5,@p6,@p7,CAST(GETDATE() AS DATE),0);`,
		w.UserID, w.Name, w.Birth, w.Address, w.Phone, w.Dept, w.Job)
	return err
}

// 동의서 받음 여부 갱신 (명단에 이미 있는 사번 대상)
func SetAgreed(db *sql.DB, userID int, agreed bool) error {
	_, err := db.Exec(`UPDATE dbo.TB_DAILY_WORKER SET agreed=@p2 WHERE user_id=@p1`, userID, agreed)
	return err
}

// 명단에서 영구 삭제 (되돌릴 수 없음)
func Delete(db *sql.DB, userID int) error {
	_, err := db.Exec(`DELETE FROM dbo.TB_DAILY_WORKER WHERE user_id=@p1`, userID)
	return err
}

func Get(db *sql.DB, userID int) (*Worker, error) {
	row := db.QueryRow(`
SELECT user_id,name,birth,address,phone,dept,job,reg_date,agreed
FROM dbo.TB_DAILY_WORKER WHERE user_id=@p1`, userID)
	var w Worker
	var name, birth, addr, phone, dept, job sql.NullString
	var reg sql.NullTime
	err := row.Scan(&w.UserID, &name, &birth, &addr, &phone, &dept, &job, &reg, &w.Agreed)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	w.Name, w.Birth, w.Address = name.String, birth.String, addr.String
	w.Phone, w.Dept, w.Job = phone.String, dept.String, job.String
	if reg.Valid {
		w.RegDate = reg.Time
	}
	return &w, nil
}

func Exists(db *sql.DB, userID int) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(1) FROM dbo.TB_DAILY_WORKER WHERE user_id=@p1`, userID).Scan(&n)
	return n > 0, err
}

func List(db *sql.DB) ([]Worker, error) {
	rows, err := db.Query(`
SELECT user_id,name,birth,address,phone,dept,job,reg_date,agreed
FROM dbo.TB_DAILY_WORKER ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Worker
	for rows.Next() {
		var w Worker
		var name, birth, addr, phone, dept, job sql.NullString
		var reg sql.NullTime
		if err := rows.Scan(&w.UserID, &name, &birth, &addr, &phone, &dept, &job, &reg, &w.Agreed); err != nil {
			return nil, err
		}
		w.Name, w.Birth, w.Address = name.String, birth.String, addr.String
		w.Phone, w.Dept, w.Job = phone.String, dept.String, job.String
		if reg.Valid {
			w.RegDate = reg.Time
		}
		out = append(out, w)
	}
	return out, rows.Err()
}
