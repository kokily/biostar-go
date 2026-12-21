package main

import (
	"log"

	"biostar-report/internal/ui"
)

func main() {
	if err := ui.Run(); err != nil {
		log.Fatal("창 생성 실패: ", err)
	}
}
