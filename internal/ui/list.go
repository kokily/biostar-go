package ui

import (
	"fmt"
	"time"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"

	"biostar-report/internal/attendance"
)

// 문자열 표를 그대로 보여 주는 모델
type textModel struct {
	walk.TableModelBase
	rows [][]string
}

func (m *textModel) RowCount() int {
	return len(m.rows)
}

func (m *textModel) Value(row, col int) interface{} {
	return m.rows[row][col]
}

func countText(rows [][]string) string {
	return fmt.Sprintf("총 %d명 · %s 기준", len(rows), time.Now().Format("15:04"))
}

// load는 처음 열 때와 새로고침할 때마다 호출됨
func (w *appWindow) showList(title string, columns []d.TableViewColumn, load func() ([][]string, error)) {
	rows, err := load()
	if err != nil {
		walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
		return
	}
	w.saveLoginID()

	model := &textModel{rows: rows}
	var dialog *walk.Dialog
	var table *walk.TableView
	var countLabel *walk.Label

	refresh := func() {
		rows, err := load()
		if err != nil {
			walk.MsgBox(dialog, "오류", err.Error(), walk.MsgBoxIconError)
			return
		}
		model.rows = rows
		model.PublishRowsReset()
		table.Invalidate() // 이전에 그린 줄이 남지 않게 전체를 다시 그림
		countLabel.SetText(countText(rows))
	}

	_, err = d.Dialog{
		AssignTo: &dialog,
		Title:    title,
		Font:     d.Font{Family: "Malgun Gothic", PointSize: 10},
		MinSize:  d.Size{Width: 460, Height: 600}, // Show가 MinSize로 크기를 정함
		Layout:   d.VBox{},
		Children: []d.Widget{
			d.Composite{
				Layout: d.HBox{MarginsZero: true},
				Children: []d.Widget{
					d.Label{AssignTo: &countLabel, Text: countText(rows)},
					d.HSpacer{},
					d.PushButton{Text: "새로고침", OnClicked: refresh},
				},
			},
			d.TableView{
				AssignTo:            &table,
				Model:               model,
				LastColumnStretched: true,
				Columns:             columns,
			},
		},
	}.Run(w.main)
	if err != nil {
		walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
	}
}

func (w *appWindow) showPresent() {
	columns := []d.TableViewColumn{
		{Title: "순번", Width: 60},
		{Title: "성명", Width: 160},
		{Title: "출근시간", Width: 100},
	}
	w.showList("오늘 출근자", columns, func() ([][]string, error) {
		present, _, _, err := attendance.LoadToday(w.idEdit.Text(), w.passEdit.Text())
		if err != nil {
			return nil, err
		}
		rows := make([][]string, len(present))
		for i, e := range present {
			rows[i] = []string{fmt.Sprint(i + 1), e.User.Name, attendance.TimeText(e.InTime)}
		}
		return rows, nil
	})
}

func (w *appWindow) showOpen() {
	columns := []d.TableViewColumn{
		{Title: "순번", Width: 60},
		{Title: "성명", Width: 140},
		{Title: "출근시간", Width: 90},
		{Title: "근로시간", Width: 90},
	}
	w.showList("미퇴근 명단", columns, func() ([][]string, error) {
		_, open, now, err := attendance.LoadToday(w.idEdit.Text(), w.passEdit.Text())
		if err != nil {
			return nil, err
		}
		rows := make([][]string, len(open))
		for i, e := range open {
			rows[i] = []string{fmt.Sprint(i + 1), e.User.Name, attendance.TimeText(e.InTime),
				attendance.DurationText(now - e.InTime)}
		}
		return rows, nil
	})
}
