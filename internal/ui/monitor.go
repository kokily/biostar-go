package ui

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"
	"github.com/lxn/win"

	"biostar-report/internal/attendance"
)

const (
	pollInterval   = 2 * time.Second
	maxMonitorRows = 1000 // 오래 켜 둬도 메모리가 늘지 않게 제한
)

// TableView에 데이터를 공급하는 모델
type eventModel struct {
	walk.TableModelBase
	items []attendance.Event // 오래된 기록이 앞, 최신 기록이 뒤
}

func (m *eventModel) RowCount() int {
	return len(m.items)
}

func (m *eventModel) Value(row, col int) interface{} {
	e := m.items[row]
	switch col {
	case 0:
		return time.Unix(e.Time, 0).UTC().Format("2006-01-02 15:04:05")
	case 1:
		return fmt.Sprint(e.ReaderID)
	case 2:
		return e.Reader
	case 3:
		return e.Name
	case 4:
		return tnaText(e.TNA)
	case 5:
		return e.UserID
	case 6:
		return e.UserName
	}
	return ""
}

// 새 기록을 맨 아래에 추가
func (m *eventModel) add(events []attendance.Event) {
	from := len(m.items)
	m.items = append(m.items, events...)
	m.PublishRowsInserted(from, len(m.items)-1) // 추가된 줄만 알림

	if extra := len(m.items) - maxMonitorRows; extra > 0 {
		m.items = m.items[extra:] // 가장 오래된 기록부터 버림
		m.PublishRowsRemoved(0, extra-1)
	}
}

func (m *eventModel) clear() {
	m.items = nil
	m.PublishRowsReset()
}

func tnaText(event int) string {
	switch event {
	case 0:
		return "출근"
	case 1:
		return "퇴근"
	case 2:
		return "복귀"
	case 3:
		return "외출"
	}
	return ""
}

type monitorWindow struct {
	dialog *walk.Dialog
	table  *walk.TableView
	status *walk.Label
	model  *eventModel
	done   chan struct{} // 닫으면 조회 고루틴이 끝남
	closed bool
}

func (w *appWindow) openMonitor() {
	if w.monitor != nil { // 이미 열려 있으면 앞으로 가져오기만 함
		w.monitor.dialog.Activate()
		return
	}

	db, err := attendance.Connect(w.idEdit.Text(), w.passEdit.Text())
	if err != nil {
		walk.MsgBox(w.main, "오류", "DB 접속 실패: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	last, err := attendance.LatestEventIdn(db)
	if err != nil {
		db.Close()
		walk.MsgBox(w.main, "오류", "기록 조회 실패: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	w.saveLoginID()

	m := &monitorWindow{model: &eventModel{}, done: make(chan struct{})}

	err = d.Dialog{
		AssignTo: &m.dialog,
		Title:    "실시간 감시",
		Font:     d.Font{Family: "Malgun Gothic", PointSize: 10},
		MinSize:  d.Size{Width: 800, Height: 400},
		Layout:   d.VBox{},
		Children: []d.Widget{
			d.Composite{
				Layout: d.HBox{MarginsZero: true},
				Children: []d.Widget{
					d.Label{AssignTo: &m.status, Text: "감시 중"},
					d.HSpacer{},
					d.PushButton{Text: "모두 지우기", OnClicked: m.model.clear},
				},
			},
			d.TableView{
				AssignTo:            &m.table,
				Model:               m.model,
				LastColumnStretched: true, // 마지막 열이 남는 너비를 채움
				Columns: []d.TableViewColumn{
					{Title: "날짜", Width: 170},
					{Title: "장치 ID", Width: 80},
					{Title: "장치", Width: 190},
					{Title: "이벤트", Width: 190},
					{Title: "근태 이벤트", Width: 100},
					{Title: "사용자 ID", Width: 90},
					{Title: "사용자", Width: 140},
				},
			},
		},
	}.Create(w.main)
	if err != nil {
		db.Close()
		walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
		return
	}

	m.dialog.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if m.closed {
			return
		}
		m.closed = true
		close(m.done)
		w.monitor = nil
		w.main.Show() // 감시 창을 닫으면 메인 창을 다시 보여 줌
	})

	// 메인 창을 숨겨도 작업 표시줄에 나타나도록 설정
	handle := m.dialog.Handle()
	exStyle := win.GetWindowLong(handle, win.GWL_EXSTYLE)
	win.SetWindowLong(handle, win.GWL_EXSTYLE, exStyle|win.WS_EX_APPWINDOW)

	w.monitor = m
	m.dialog.Show() // Run과 달리 메인 창을 막지 않음
	// Show가 크기와 위치를 다시 정하므로 그 뒤에 지정
	m.dialog.SetSize(walk.Size{Width: 1050, Height: 760})
	centerOnScreen(m.dialog)
	w.main.Hide()

	go m.poll(db, last)
}

// 별도 고루틴에서 실행. 화면은 Synchronize 안에서만 바꿈
func (m *monitorWindow) poll(db *sql.DB, last int64) {
	defer db.Close()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.done:
			return
		case <-ticker.C:
		}

		events, err := attendance.LoadEvents(db, last)
		if err == nil && len(events) > 0 {
			last = events[len(events)-1].LogIdn
		}

		m.dialog.Synchronize(func() {
			if m.closed {
				return
			}
			if err != nil {
				m.status.SetText("연결 오류: " + err.Error())
				return
			}
			if len(events) > 0 {
				m.model.add(events)
				m.table.Invalidate()                              // 화면 전체를 다시 그림
				m.table.EnsureItemVisible(m.model.RowCount() - 1) // 최신 줄로 스크롤
			}
			m.status.SetText("감시 중 · 마지막 확인 " + time.Now().Format("15:04:05"))
		})
	}
}
