package attendance

import (
	"encoding/csv"
	"os"
)

func writeCSV(path string, rows []Row) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := file.WriteString("\xEF\xBB\xBF"); err != nil {
		return err
	}

	writer := csv.NewWriter(file)
	writer.UseCRLF = true

	err = writer.Write([]string{"날짜", "ID", "이름", "부서", "출근", "퇴근", "근무시간", "상태"})
	if err != nil {
		return err
	}

	for _, row := range rows {
		err := writer.Write([]string{row.Date, row.User.ID, row.User.Name, row.User.Department,
			row.In, row.Out, row.Work, row.Status})
		if err != nil {
			return err
		}
	}

	writer.Flush()
	return writer.Error()
}
