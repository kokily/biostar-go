package ui

import (
	"database/sql"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"biostar-report/internal/attendance"
	"biostar-report/internal/contract"
	"biostar-report/internal/dailyform"
	"biostar-report/internal/roster"
)

type appWindow struct {
	main        *walk.MainWindow
	idEdit      *walk.LineEdit
	passEdit    *walk.LineEdit
	rememberBox *walk.CheckBox
	startEdit   *walk.DateEdit
	endEdit     *walk.DateEdit
	monitor     *monitorWindow // 열려 있지 않으면 nil
}

func pickedDay(edit *walk.DateEdit) int64 {
	return attendance.PickedDay(edit.Date())
}

// 오늘 0시 (이 PC 시간 기준)
func localToday() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
}

func (w *appWindow) setRange(start, end time.Time) {
	w.startEdit.SetDate(start)
	w.endEdit.SetDate(end)
}

// 창을 주 모니터 가운데로 이동
func centerOnScreen(form walk.Form) {
	handle := form.Handle()
	var rect win.RECT
	win.GetWindowRect(handle, &rect)
	x := (win.GetSystemMetrics(win.SM_CXSCREEN) - (rect.Right - rect.Left)) / 2
	y := (win.GetSystemMetrics(win.SM_CYSCREEN) - (rect.Bottom - rect.Top)) / 2
	win.SetWindowPos(handle, 0, x, y, 0, 0, win.SWP_NOSIZE|win.SWP_NOZORDER)
}

func (w *appWindow) askSavePath(startDay, endDay int64) (string, bool) {
	dialog := walk.FileDialog{
		Title:    "보고서 저장",
		Filter:   "CSV 문서 (*.csv)|*.csv",
		FilePath: fmt.Sprintf("근태보고서_%s_%s.csv", attendance.DateText(startDay), attendance.DateText(endDay)),
	}
	if folder, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil {
		dialog.InitialDirPath = folder
	}

	accepted, err := dialog.ShowSave(w.main)
	if err != nil || !accepted {
		return "", false
	}

	path := dialog.FilePath
	if !strings.EqualFold(filepath.Ext(path), ".csv") {
		path += ".csv" // 이름만 입력해도 CSV로 저장
	}
	return path, true
}

func (w *appWindow) saveLoginID() {
	if w.rememberBox.Checked() {
		attendance.SaveSetting("LoginId", w.idEdit.Text())
	} else {
		attendance.SaveSetting("LoginId", "")
	}
}

func (w *appWindow) onExport() {
	startDay := pickedDay(w.startEdit)
	endDay := pickedDay(w.endEdit)
	if startDay > endDay {
		walk.MsgBox(w.main, "확인", "시작일이 종료일보다 늦습니다.", walk.MsgBoxIconWarning)
		return
	}

	path, ok := w.askSavePath(startDay, endDay)
	if !ok {
		return
	}

	summary, err := attendance.GenerateReport(w.idEdit.Text(), w.passEdit.Text(), startDay, endDay, path)
	if err != nil {
		walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
		return
	}

	w.saveLoginID()
	walk.MsgBox(w.main, "완료", summary, walk.MsgBoxIconInformation)
}

func Run() error {
	w := &appWindow{}

	white := d.SolidColorBrush{Color: walk.RGB(255, 255, 255)}
	gray := walk.RGB(90, 96, 105)

	err := d.MainWindow{
		AssignTo:   &w.main,
		Title:      "근태 보고서",
		Font:       d.Font{Family: "Malgun Gothic", PointSize: 10},
		Background: white,
		Size:       d.Size{Width: 400, Height: 616},
		MinSize:    d.Size{Width: 400, Height: 616},
		MaxSize:    d.Size{Width: 400, Height: 616},
		Layout: d.VBox{
			Margins: d.Margins{Left: 24, Top: 20, Right: 24, Bottom: 20},
			Spacing: 6,
		},
		Children: []d.Widget{
			d.Composite{
				Layout: d.HBox{MarginsZero: true},
				Children: []d.Widget{
					d.Label{
						Text: "근태 보고서",
						Font: d.Font{Family: "Malgun Gothic", PointSize: 18, Bold: true},
					},
					d.HSpacer{},
					d.PushButton{
						Text:      "서버 설정",
						MaxSize:   d.Size{Width: 90},
						OnClicked: w.showSettings,
					},
				},
			},
			d.Label{Text: "BioStar 출퇴근 기록을 CSV로 저장합니다.", TextColor: gray},

			d.VSpacer{Size: 8},
			d.Label{Text: "ID"},
			d.LineEdit{AssignTo: &w.idEdit},
			d.VSpacer{Size: 4},
			d.Label{Text: "비밀번호"},
			d.LineEdit{AssignTo: &w.passEdit, PasswordMode: true},
			d.Composite{ // 체크박스를 왼쪽에 붙임
				Layout: d.HBox{MarginsZero: true},
				Children: []d.Widget{
					d.CheckBox{AssignTo: &w.rememberBox, Text: "ID 저장"},
					d.HSpacer{},
				},
			},

			d.VSpacer{Size: 4},
			d.Composite{
				Layout: d.Grid{Columns: 4, MarginsZero: true, Spacing: 6},
				Children: []d.Widget{
					d.PushButton{
						Text: "어제",
						OnClicked: func() {
							day := localToday().AddDate(0, 0, -1)
							w.setRange(day, day)
						},
					},
					d.PushButton{
						Text: "오늘",
						OnClicked: func() {
							w.setRange(localToday(), localToday())
						},
					},
					d.PushButton{
						Text: "이번 달",
						OnClicked: func() {
							today := localToday()
							first := today.AddDate(0, 0, 1-today.Day())
							w.setRange(first, today)
						},
					},
					d.PushButton{
						Text: "지난달",
						OnClicked: func() {
							today := localToday()
							thisFirst := today.AddDate(0, 0, 1-today.Day())
							w.setRange(thisFirst.AddDate(0, -1, 0), thisFirst.AddDate(0, 0, -1))
						},
					},
				},
			},

			d.Composite{
				Layout: d.Grid{Columns: 2, MarginsZero: true, Spacing: 8},
				Children: []d.Widget{
					d.Label{Text: "시작일"},
					d.Label{Text: "종료일"},
					d.DateEdit{AssignTo: &w.startEdit},
					d.DateEdit{AssignTo: &w.endEdit},
				},
			},

			d.VSpacer{Size: 8},
			d.PushButton{
				Text:      "직원 근태 추출",
				MinSize:   d.Size{Height: 38},
				OnClicked: w.onExport,
			},
			d.PushButton{
				Text:      "일용직 근태 추출",
				MinSize:   d.Size{Height: 38},
				OnClicked: w.onExportDaily,
			},
			d.PushButton{
				Text:      "일용직 계약서 출력",
				MinSize:   d.Size{Height: 38},
				OnClicked: w.onExportContract,
			},
			d.PushButton{
				Text:      "일용직 명단 관리",
				MinSize:   d.Size{Height: 38},
				OnClicked: w.showRoster,
			},
			d.PushButton{
				Text:      "실시간 감시",
				MinSize:   d.Size{Height: 38},
				OnClicked: w.openMonitor,
			},
			d.Composite{
				Layout: d.Grid{Columns: 2, MarginsZero: true, Spacing: 8},
				Children: []d.Widget{
					d.PushButton{
						Text:      "오늘 출근자",
						MinSize:   d.Size{Height: 38},
						OnClicked: w.showPresent,
					},
					d.PushButton{
						Text:      "퇴근 미기록",
						MinSize:   d.Size{Height: 38},
						OnClicked: w.showOpen,
					},
				},
			},
			d.VSpacer{}, // 남는 공간을 아래로 몰아줌
		},
	}.Create()
	if err != nil {
		return err
	}

	// 최대화 버튼 제거
	handle := w.main.Handle()
	style := win.GetWindowLong(handle, win.GWL_STYLE)
	win.SetWindowLong(handle, win.GWL_STYLE, style&^win.WS_MAXIMIZEBOX)

	centerOnScreen(w.main)

	today := localToday()
	w.setRange(today.AddDate(0, 0, 1-today.Day()), today) // 처음에는 이번 달

	savedID := attendance.LoadSetting("LoginId", "")
	w.idEdit.SetText(savedID)
	w.rememberBox.SetChecked(true)
	if savedID != "" {
		w.passEdit.SetFocus()
	} else {
		w.idEdit.SetFocus()
	}

	w.main.Run()
	return nil
}

func (w *appWindow) showSettings() {
	var dialog *walk.Dialog
	var ipEdit, instanceEdit *walk.LineEdit
	var saveButton, cancelButton *walk.PushButton

	save := func() {
		ip := ipEdit.Text()
		instance := instanceEdit.Text()
		if !attendance.ValidServerText.MatchString(ip) || !attendance.ValidServerText.MatchString(instance) {
			walk.MsgBox(dialog, "확인", "서버 주소나 인스턴스 이름이 올바르지 않습니다.",
				walk.MsgBoxIconWarning)
			return
		}
		if attendance.SaveSetting("ServerIp", ip) != nil || attendance.SaveSetting("ServerInstance", instance) != nil {
			walk.MsgBox(dialog, "오류", "설정을 저장할 수 없습니다.", walk.MsgBoxIconError)
			return
		}
		dialog.Accept()
	}

	_, err := d.Dialog{
		AssignTo:      &dialog,
		Title:         "서버 설정",
		Font:          d.Font{Family: "Malgun Gothic", PointSize: 10},
		MinSize:       d.Size{Width: 340, Height: 180},
		DefaultButton: &saveButton,
		CancelButton:  &cancelButton,
		Layout:        d.VBox{},
		Children: []d.Widget{
			d.Composite{
				Layout: d.Grid{Columns: 2, MarginsZero: true, Spacing: 10},
				Children: []d.Widget{
					d.Label{Text: "서버 IP"},
					d.LineEdit{AssignTo: &ipEdit, Text: attendance.ServerIP()},
					d.Label{Text: "인스턴스"},
					d.LineEdit{AssignTo: &instanceEdit, Text: attendance.ServerInstance()},
				},
			},
			d.Composite{
				Layout: d.HBox{MarginsZero: true},
				Children: []d.Widget{
					d.HSpacer{},
					d.PushButton{AssignTo: &saveButton, Text: "저장", OnClicked: save},
					d.PushButton{AssignTo: &cancelButton, Text: "취소",
						OnClicked: func() { dialog.Cancel() }},
				},
			},
		},
	}.Run(w.main)
	if err != nil {
		walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
	}
}

// 생년월일 표시용 (19830219 → 1983-02-19, 830219 → 1983-02-19)
func formatBirth(s string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	switch len(d) {
	case 8:
		return d[0:4] + "-" + d[4:6] + "-" + d[6:8]
	case 6:
		c := "19"
		if d[0:2] < "31" {
			c = "20"
		}
		return c + d[0:2] + "-" + d[2:4] + "-" + d[4:6]
	}
	return s
}

// 부서명에 포함된 키워드로 양식 페이지를 찾음
func pageOf(dept string) string {
	for _, p := range []string{"조리", "연회", "주차", "프론트", "폐백"} {
		if strings.Contains(dept, p) {
			return p
		}
	}
	return ""
}

func (w *appWindow) askDailySavePath(day time.Time) (string, bool) {
	dialog := walk.FileDialog{
		Title:    "일용직 출근부 저장",
		Filter:   "한글 문서 (*.hwpx)|*.hwpx",
		FilePath: fmt.Sprintf("일용직출근부_%04d%02d%02d.hwpx", day.Year(), int(day.Month()), day.Day()),
	}
	if folder, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil {
		dialog.InitialDirPath = folder
	}
	accepted, err := dialog.ShowSave(w.main)
	if err != nil || !accepted {
		return "", false
	}
	path := dialog.FilePath
	if !strings.EqualFold(filepath.Ext(path), ".hwpx") {
		path += ".hwpx"
	}
	return path, true
}

func (w *appWindow) onExportDaily() {
	day := w.startEdit.Date() // 하루치: 시작일 기준
	rows, err := attendance.LoadDaily(w.idEdit.Text(), w.passEdit.Text(), attendance.PickedDay(day))
	if err != nil {
		walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
		return
	}

	// 명단에서 생년월일·신규기존 보강 (DB 없으면 이름/시각만)
	var rdb *sql.DB
	if db, e := w.connectRoster(); e == nil {
		rdb = db
		defer rdb.Close()
	}

	byPage := map[string][]dailyform.Worker{}
	mapped := 0
	for _, r := range rows {
		p := pageOf(r.Dept)
		if p == "" {
			continue
		}
		worker := dailyform.Worker{Name: r.Name, In: r.In, Out: r.Out}
		if rdb != nil {
			if id, err := strconv.Atoi(r.UserID); err == nil {
				if wk, _ := roster.Get(rdb, id); wk != nil {
					worker.Birth = formatBirth(wk.Birth)
					if wk.Agreed {
						worker.Status = "기존"
					} else {
						worker.Status = "신규"
					}
				} else {
					worker.Status = "신규" // 명단에 없으면 신규로 표기
				}
			}
		}
		byPage[p] = append(byPage[p], worker)
		mapped++
	}
	if mapped == 0 {
		walk.MsgBox(w.main, "확인", "해당 날짜에 일용직 출근 기록이 없습니다.", walk.MsgBoxIconWarning)
		return
	}

	path, ok := w.askDailySavePath(day)
	if !ok {
		return
	}
	if err := dailyform.Fill(day, byPage, path); err != nil {
		walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
		return
	}
	w.saveLoginID()

	msg := fmt.Sprintf("일용직 출근부를 저장했습니다. (%d명)\n\n한글로 열까요?", mapped)
	if walk.MsgBox(w.main, "완료", msg, walk.MsgBoxYesNo|walk.MsgBoxIconInformation) == walk.DlgCmdYes {
		exec.Command("cmd", "/c", "start", "", path).Start()
	}
}

// 명단 DB 접속 (없으면 생성 시도)
func (w *appWindow) connectRoster() (*sql.DB, error) {
	db, err := roster.Connect(w.idEdit.Text(), w.passEdit.Text())
	if err != nil {
		if e2 := roster.EnsureSchema(w.idEdit.Text(), w.passEdit.Text()); e2 != nil {
			return nil, e2
		}
		return roster.Connect(w.idEdit.Text(), w.passEdit.Text())
	}
	return db, nil
}

func (w *appWindow) askContractSavePath(day time.Time) (string, bool) {
	dialog := walk.FileDialog{
		Title:    "일용직 계약서 저장",
		Filter:   "엑셀 문서 (*.xlsx)|*.xlsx",
		FilePath: fmt.Sprintf("일용직계약서_%04d%02d%02d.xlsx", day.Year(), int(day.Month()), day.Day()),
	}
	if folder, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil {
		dialog.InitialDirPath = folder
	}
	accepted, err := dialog.ShowSave(w.main)
	if err != nil || !accepted {
		return "", false
	}
	path := dialog.FilePath
	if !strings.EqualFold(filepath.Ext(path), ".xlsx") {
		path += ".xlsx"
	}
	return path, true
}

// 선택한 날짜에 출근한 일용직을 찾아, 명단 정보로 계약서를 생성한다.
func (w *appWindow) onExportContract() {
	day := w.startEdit.Date() // 하루치: 시작일 기준
	rows, err := attendance.LoadDaily(w.idEdit.Text(), w.passEdit.Text(), attendance.PickedDay(day))
	if err != nil {
		walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
		return
	}
	if len(rows) == 0 {
		walk.MsgBox(w.main, "확인", "해당 날짜에 일용직 출근 기록이 없습니다.", walk.MsgBoxIconWarning)
		return
	}

	db, err := w.connectRoster()
	if err != nil {
		walk.MsgBox(w.main, "오류", "명단 DB 접속 실패:\n"+err.Error(), walk.MsgBoxIconError)
		return
	}
	defer db.Close()

	var workers []roster.Worker
	var missing []string // 명단에 없는 출근자 (이름 사번)
	for _, r := range rows {
		id, err := strconv.Atoi(r.UserID)
		if err != nil {
			continue
		}
		wk, err := roster.Get(db, id)
		if err != nil {
			walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
			return
		}
		if wk == nil {
			missing = append(missing, fmt.Sprintf("%s(%d)", r.Name, id))
			continue
		}
		workers = append(workers, *wk)
	}

	if len(workers) == 0 {
		msg := "출근자 중 명단에 등록된 사람이 없어 계약서를 만들 수 없습니다."
		if len(missing) > 0 {
			msg += "\n\n명단에 없는 출근자:\n" + strings.Join(missing, ", ") +
				"\n\n[일용직 명단 관리]에서 먼저 등록하세요."
		}
		walk.MsgBox(w.main, "확인", msg, walk.MsgBoxIconWarning)
		return
	}

	path, ok := w.askContractSavePath(day)
	if !ok {
		return
	}
	if err := contract.Generate(path, workers); err != nil {
		walk.MsgBox(w.main, "오류", "계약서 생성 실패:\n"+err.Error(), walk.MsgBoxIconError)
		return
	}
	w.saveLoginID()

	newCnt := 0
	for _, wk := range workers {
		if !wk.Agreed {
			newCnt++
		}
	}
	msg := fmt.Sprintf("계약서를 저장했습니다. (%d명, 신규 %d명 동의서 포함)", len(workers), newCnt)
	if len(missing) > 0 {
		msg += fmt.Sprintf("\n\n명단에 없어 제외된 %d명:\n%s", len(missing), strings.Join(missing, ", "))
	}
	msg += "\n\n엑셀로 열까요? (열린 뒤 전체 인쇄)"
	if walk.MsgBox(w.main, "완료", msg, walk.MsgBoxYesNo|walk.MsgBoxIconInformation) == walk.DlgCmdYes {
		exec.Command("cmd", "/c", "start", "", path).Start()
	}
}
