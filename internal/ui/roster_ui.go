package ui

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"

	"biostar-report/internal/roster"
	"biostar-report/internal/sheet"
)

type rosterModel struct {
	walk.TableModelBase
	items []roster.Worker
}

func (m *rosterModel) RowCount() int { return len(m.items) }

func (m *rosterModel) Value(row, col int) interface{} {
	w := m.items[row]
	switch col {
	case 0:
		return w.UserID
	case 1:
		return w.Name
	case 2:
		return w.Dept
	case 3:
		return w.Birth
	case 4:
		return w.Phone
	case 5:
		if w.Agreed {
			return "기존"
		}
		return "신규"
	}
	return ""
}

func (w *appWindow) showRoster() {
	db, err := roster.Connect(w.idEdit.Text(), w.passEdit.Text())
	if err != nil {
		// DB가 아직 없을 수 있으니 생성 시도
		if e2 := roster.EnsureSchema(w.idEdit.Text(), w.passEdit.Text()); e2 != nil {
			walk.MsgBox(w.main, "오류", "명단 DB 접속/생성 실패:\n"+e2.Error(), walk.MsgBoxIconError)
			return
		}
		db, err = roster.Connect(w.idEdit.Text(), w.passEdit.Text())
		if err != nil {
			walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
			return
		}
	}
	defer db.Close()
	w.saveLoginID()

	model := &rosterModel{}
	reload := func() {
		list, err := roster.List(db)
		if err != nil {
			walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
			return
		}
		model.items = list
		model.PublishRowsReset()
	}
	reload()

	var dlg *walk.Dialog
	var idEdit, nameEdit, birthEdit, addrEdit, phoneEdit, jobEdit *walk.LineEdit
	var deptCombo *walk.ComboBox
	var agreedCheck *walk.CheckBox
	var table *walk.TableView

	clear := func() {
		table.SetCurrentIndex(-1)
		idEdit.SetText("")
		nameEdit.SetText("")
		birthEdit.SetText("")
		addrEdit.SetText("")
		phoneEdit.SetText("")
		deptCombo.SetText("")
		jobEdit.SetText("")
		agreedCheck.SetChecked(false)
		idEdit.SetFocus()
	}

	save := func() {
		id, err := strconv.Atoi(idEdit.Text())
		if err != nil || id < 700 {
			walk.MsgBox(dlg, "확인", "사번은 700 이상의 숫자여야 합니다.", walk.MsgBoxIconWarning)
			return
		}
		// 이미 등록된 사번이면 '수정' → 확인 받기
		existing := false
		for _, it := range model.items {
			if it.UserID == id {
				existing = true
				break
			}
		}
		if existing {
			if walk.MsgBox(dlg, "수정 확인",
				strconv.Itoa(id)+" "+nameEdit.Text()+" 님의 정보를 수정하시겠습니까?",
				walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
				return
			}
		}
		phone := roster.FormatPhone(phoneEdit.Text())
		phoneEdit.SetText(phone) // 하이픈 자동 적용 결과를 화면에도 반영
		wk := roster.Worker{
			UserID:  id,
			Name:    nameEdit.Text(),
			Birth:   birthEdit.Text(),
			Address: addrEdit.Text(),
			Phone:   phone,
			Dept:    deptCombo.Text(),
			Job:     jobEdit.Text(),
		}
		if err := roster.Save(db, wk); err != nil {
			walk.MsgBox(dlg, "오류", err.Error(), walk.MsgBoxIconError)
			return
		}
		if err := roster.SetAgreed(db, id, agreedCheck.Checked()); err != nil {
			walk.MsgBox(dlg, "오류", err.Error(), walk.MsgBoxIconError)
			return
		}
		reload()
	}

	// 선택한 사람(표에서 다중 선택 가능) 삭제 — 영구, 되돌릴 수 없음
	remove := func() {
		// 표에서 선택된 행 전체를 대상으로
		var targets []roster.Worker
		for _, i := range table.SelectedIndexes() {
			if i >= 0 && i < len(model.items) {
				targets = append(targets, model.items[i])
			}
		}
		// 선택이 없으면 입력칸의 사번 1명으로 대체
		if len(targets) == 0 {
			id, err := strconv.Atoi(idEdit.Text())
			if err != nil {
				walk.MsgBox(dlg, "확인", "삭제할 사람을 표에서 선택하세요.", walk.MsgBoxIconWarning)
				return
			}
			for _, it := range model.items {
				if it.UserID == id {
					targets = append(targets, it)
					break
				}
			}
			if len(targets) == 0 {
				walk.MsgBox(dlg, "확인", "명단에 없는 사번입니다.", walk.MsgBoxIconWarning)
				return
			}
		}

		var msg string
		if len(targets) == 1 {
			msg = fmt.Sprintf("%d %s 님을 명단에서 영구 삭제합니다.\n되돌릴 수 없습니다. 삭제하시겠습니까?",
				targets[0].UserID, targets[0].Name)
		} else {
			msg = fmt.Sprintf("선택한 %d명을 명단에서 영구 삭제합니다.\n되돌릴 수 없습니다. 삭제하시겠습니까?",
				len(targets))
		}
		if walk.MsgBox(dlg, "⚠ 삭제 확인", msg,
			walk.MsgBoxYesNo|walk.MsgBoxIconWarning|walk.MsgBoxDefButton2) != walk.DlgCmdYes {
			return
		}

		deleted := 0
		for _, t := range targets {
			if err := roster.Delete(db, t.UserID); err != nil {
				walk.MsgBox(dlg, "오류",
					fmt.Sprintf("%d %s 삭제 실패:\n%s", t.UserID, t.Name, err.Error()),
					walk.MsgBoxIconError)
				break
			}
			deleted++
		}
		clear()
		reload()
		if len(targets) > 1 {
			walk.MsgBox(dlg, "삭제 완료", fmt.Sprintf("%d명 삭제 완료.", deleted), walk.MsgBoxIconInformation)
		}
	}

	// 업로드용 빈 양식(xlsx) 다운로드
	downloadTemplate := func() {
		fd := walk.FileDialog{
			Title: "업로드 양식 저장",
			// walk 버그: Filter 설명에 "일"(U+C77C, 하위바이트 0x7C=|)이 있으면
			// 구분자로 오인되어 깨짐 → "파일" 대신 "문서" 사용.
			Filter:   "엑셀 문서 (*.xlsx)|*.xlsx",
			FilePath: "일용직_명단_양식.xlsx",
		}
		ok, err := fd.ShowSave(dlg)
		if err != nil {
			walk.MsgBox(dlg, "오류", err.Error(), walk.MsgBoxIconError)
			return
		}
		if !ok {
			return
		}
		path := fd.FilePath
		if !strings.HasSuffix(strings.ToLower(path), ".xlsx") {
			path += ".xlsx"
		}
		if err := sheet.WriteRosterTemplate(path); err != nil {
			walk.MsgBox(dlg, "오류", "양식 생성 실패:\n"+err.Error(), walk.MsgBoxIconError)
			return
		}
		walk.MsgBox(dlg, "완료",
			"업로드 양식을 저장했습니다.\n\n"+path+
				"\n\n헤더(사번·성명·부서·업무내용·주소·생년월일·전화번호)는 그대로 두고,\n"+
				"2행부터 입력하세요. 사번은 701부터 숫자로 넣으세요.\n(예시 행은 업로드 시 자동으로 건너뜁니다.)",
			walk.MsgBoxIconInformation)
		exec.Command("cmd", "/c", "start", "", path).Start()
	}

	// 명단 엑셀 업로드 → roster DB 일괄 저장
	upload := func() {
		fd := walk.FileDialog{
			Title:  "명단 엑셀 선택",
			Filter: "엑셀 문서 (*.xlsx)|*.xlsx|모든 형식 (*.*)|*.*",
		}
		ok, err := fd.ShowOpen(dlg)
		if err != nil {
			walk.MsgBox(dlg, "오류", err.Error(), walk.MsgBoxIconError)
			return
		}
		if !ok {
			return
		}
		workers, skipped, err := sheet.ReadRoster(fd.FilePath)
		if err != nil {
			walk.MsgBox(dlg, "오류", "엑셀 읽기 실패:\n"+err.Error(), walk.MsgBoxIconError)
			return
		}
		saved := 0
		for _, wk := range workers {
			if err := roster.Save(db, wk); err != nil {
				walk.MsgBox(dlg, "오류",
					fmt.Sprintf("%d %s 저장 실패:\n%s", wk.UserID, wk.Name, err.Error()),
					walk.MsgBoxIconError)
				break
			}
			// 엑셀 업로드로 추가하는 사람은 전원 '기존'(동의서 제외)으로
			if err := roster.SetAgreed(db, wk.UserID, true); err != nil {
				walk.MsgBox(dlg, "오류",
					fmt.Sprintf("%d %s 구분 설정 실패:\n%s", wk.UserID, wk.Name, err.Error()),
					walk.MsgBoxIconError)
				break
			}
			saved++
		}
		reload()
		msg := fmt.Sprintf("%d명 저장 완료. (전원 '기존'으로 등록)", saved)
		if len(skipped) > 0 {
			msg += fmt.Sprintf("\n\n사번이 없어 건너뛴 %d명:\n%s\n\n(사번을 채워 다시 업로드하세요.)",
				len(skipped), strings.Join(skipped, ", "))
		}
		walk.MsgBox(dlg, "업로드 결과", msg, walk.MsgBoxIconInformation)
	}

	// 현재 명단 → BioStar 가져오기 CSV 생성
	exportCSV := func() {
		if len(model.items) == 0 {
			walk.MsgBox(dlg, "확인", "명단이 비어 있습니다.", walk.MsgBoxIconWarning)
			return
		}
		fd := walk.FileDialog{
			Title:    "BioStar 가져오기 CSV 저장",
			Filter:   "CSV 문서 (*.csv)|*.csv",
			FilePath: "biostar_가져오기.csv",
		}
		ok, err := fd.ShowSave(dlg)
		if err != nil {
			walk.MsgBox(dlg, "오류", err.Error(), walk.MsgBoxIconError)
			return
		}
		if !ok {
			return
		}
		path := fd.FilePath
		if !strings.HasSuffix(strings.ToLower(path), ".csv") {
			path += ".csv"
		}
		if err := sheet.ExportBioStarImport(path, model.items); err != nil {
			walk.MsgBox(dlg, "오류", "CSV 생성 실패:\n"+err.Error(), walk.MsgBoxIconError)
			return
		}
		walk.MsgBox(dlg, "완료",
			fmt.Sprintf("%d명 → BioStar 가져오기 CSV 생성 완료.\n\n%s\n\nBioStar에서 [사용자 → 파일에서 가져오기]로 불러오세요.",
				len(model.items), path),
			walk.MsgBoxIconInformation)
	}

	if _, err := (d.Dialog{
		AssignTo: &dlg,
		Title:    "일용직 명단 관리",
		Font:     d.Font{Family: "Malgun Gothic", PointSize: 10},
		MinSize:  d.Size{Width: 720, Height: 520},
		Layout:   d.VBox{},
		Children: []d.Widget{
			d.TableView{
				AssignTo:            &table,
				Model:               model,
				MultiSelection:      true,
				LastColumnStretched: true,
				Columns: []d.TableViewColumn{
					{Title: "사번", Width: 70},
					{Title: "성명", Width: 90},
					{Title: "부서", Width: 90},
					{Title: "생년월일", Width: 100},
					{Title: "연락처", Width: 120},
					{Title: "구분", Width: 55},
				},
				OnCurrentIndexChanged: func() {
					i := table.CurrentIndex()
					if i < 0 || i >= len(model.items) {
						return
					}
					wk := model.items[i]
					idEdit.SetText(strconv.Itoa(wk.UserID))
					nameEdit.SetText(wk.Name)
					birthEdit.SetText(wk.Birth)
					addrEdit.SetText(wk.Address)
					phoneEdit.SetText(wk.Phone)
					deptCombo.SetText(wk.Dept)
					jobEdit.SetText(wk.Job)
					agreedCheck.SetChecked(wk.Agreed)
				},
			},
			d.Composite{
				Layout: d.Grid{Columns: 2, Spacing: 6},
				Children: []d.Widget{
					d.Label{Text: "사번(700+)"}, d.LineEdit{AssignTo: &idEdit},
					d.Label{Text: "성명"}, d.LineEdit{AssignTo: &nameEdit},
					d.Label{Text: "생년월일"}, d.LineEdit{AssignTo: &birthEdit},
					d.Label{Text: "연락처"}, d.LineEdit{AssignTo: &phoneEdit,
						OnEditingFinished: func() { phoneEdit.SetText(roster.FormatPhone(phoneEdit.Text())) }},
					d.Label{Text: "부서"}, d.ComboBox{AssignTo: &deptCombo, Editable: true,
						Model: []string{"조리", "연회", "주차", "프론트", "폐백"}},
					d.Label{Text: "업무내용"}, d.LineEdit{AssignTo: &jobEdit},
					d.Label{Text: "주소"}, d.LineEdit{AssignTo: &addrEdit},
					d.Label{Text: "동의서 받음"}, d.CheckBox{AssignTo: &agreedCheck, Text: "체크 시 기존(동의서 제외)"},
				},
			},
			d.Composite{
				Layout: d.HBox{},
				Children: []d.Widget{
					d.PushButton{
						Text:       "⚠ 삭제",
						Background: d.SolidColorBrush{Color: walk.RGB(200, 32, 32)},
						OnClicked:  remove,
					},
					d.PushButton{Text: "양식 다운로드", OnClicked: downloadTemplate},
					d.PushButton{Text: "엑셀 업로드", OnClicked: upload},
					d.PushButton{Text: "BioStar 가져오기 CSV 생성", OnClicked: exportCSV},
					d.HSpacer{},
					d.PushButton{Text: "새로 입력", OnClicked: clear},
					d.PushButton{Text: "저장(추가/수정)", OnClicked: save},
					d.PushButton{Text: "닫기", OnClicked: func() { dlg.Accept() }},
				},
			},
		},
	}).Run(w.main); err != nil {
		walk.MsgBox(w.main, "오류", err.Error(), walk.MsgBoxIconError)
	}
}
