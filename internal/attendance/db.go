package attendance

import (
	"database/sql"
	"net/url"
	"strconv"

	_ "github.com/microsoft/go-mssqldb"
)

const punchQuery = `
SELECT L.nUserID, L.nDateTime, L.nTNAEvent
FROM (
	SELECT nEventLogIdn, nDateTime, nUserID, nTNAEvent, nEventIdn FROM TB_EVENT_LOG
	UNION
	SELECT nEventLogIdn, nDateTime, nUserID, nTNAEvent, nEventIdn FROM TB_EVENT_LOG_BK
) L
WHERE L.nUserID <> 0
	AND L.nTNAEvent IN (0, 1)
	AND L.nEventIdn IN (39, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53,
		55, 58, 59, 61, 62, 151)
	AND L.nDateTime >= @p1
	AND L.nDateTime < @p2
ORDER BY L.nUserID, L.nDateTime, L.nEventLogIdn`

const eventQuery = `
SELECT TOP 200 L.nEventLogIdn, L.nDateTime, L.nReaderIdn, R.sName, E.sName,
	L.nTNAEvent, L.nUserID, U.sUserName
FROM TB_EVENT_LOG L
LEFT JOIN TB_READER R ON R.nReaderIdn = L.nReaderIdn
LEFT JOIN TB_EVENT_DATA E ON E.nEventIdn = L.nEventIdn
LEFT JOIN TB_USER U ON U.sUserID = CAST(L.nUserID AS varchar(64))
WHERE L.nEventLogIdn > @p1
	AND L.nUserID <> 0
ORDER BY L.nEventLogIdn`

func Connect(loginID, password string) (*sql.DB, error) {
	query := url.Values{}
	query.Set("database", "BioStar")
	query.Set("encrypt", "true")
	query.Set("TrustServerCertificate", "true")

	connURL := url.URL{
		Scheme:   "sqlserver",
		User:     url.UserPassword(loginID, password),
		Host:     ServerIP(),
		Path:     ServerInstance(),
		RawQuery: query.Encode(),
	}

	db, err := sql.Open("sqlserver", connURL.String())
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func loadUsers(db *sql.DB) ([]User, error) {
	rows, err := db.Query(`
		SELECT U.sUserID, U.sUserName, D.sName
		FROM TB_USER U
		LEFT JOIN TB_USER_DEPT D ON D.nDepartmentIdn = U.nDepartmentIdn
		ORDER BY D.sName, U.nUserIdn`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var id string
		var name, department sql.NullString
		if err := rows.Scan(&id, &name, &department); err != nil {
			return nil, err
		}
		users = append(users, User{id, name.String, department.String})
	}
	return users, rows.Err()
}

func loadPunches(db *sql.DB, from, to int64) (map[string][]Punch, error) {
	rows, err := db.Query(punchQuery, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	punches := make(map[string][]Punch)
	for rows.Next() {
		var userID int64
		var p Punch
		if err := rows.Scan(&userID, &p.Time, &p.Event); err != nil {
			return nil, err
		}
		key := strconv.FormatInt(userID, 10)
		punches[key] = append(punches[key], p)
	}
	return punches, rows.Err()
}

func LatestEventIdn(db *sql.DB) (int64, error) {
	var idn int64
	err := db.QueryRow("SELECT ISNULL(MAX(nEventLogIdn), 0) FROM TB_EVENT_LOG").Scan(&idn)
	return idn, err
}

func LoadEvents(db *sql.DB, after int64) ([]Event, error) {
	rows, err := db.Query(eventQuery, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		var e Event
		var reader, name, userName sql.NullString
		var userID int64
		err := rows.Scan(&e.LogIdn, &e.Time, &e.ReaderID, &reader, &name,
			&e.TNA, &userID, &userName)
		if err != nil {
			return nil, err
		}
		e.Reader = reader.String
		e.Name = name.String
		e.UserID = strconv.FormatInt(userID, 10)
		e.UserName = userName.String
		events = append(events, e)
	}
	return events, rows.Err()
}
