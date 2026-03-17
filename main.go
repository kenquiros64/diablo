package main

import (
	"fmt"
	"log"
)

func main() {
	printService := NewPrintService()
	err := printService.CheckPrinterReady("EPSON_TM_T20IV_SP")
	if err != nil {
		log.Fatalf("Error checking printer ready: %v", err)
	}
	err = printService.PrintTicket("EPSON_TM_T20IV_SP")
	if err != nil {
		log.Fatalf("Error printing ticket: %v", err)
	}
	fmt.Println("Ticket printed successfully")
}
