package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"

	"github.com/DevLumuz/go-escpos"
)

// lpWriteCloser wraps an lp process stdin for ESC/POS raw output. Implements io.ReadWriteCloser
// (Read returns 0, io.EOF so escpos.NewPrinter can use it).
type lpWriteCloser struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
}

func (w *lpWriteCloser) Write(p []byte) (n int, err error) { return w.stdin.Write(p) }
func (w *lpWriteCloser) Read(_ []byte) (n int, err error)  { return 0, io.EOF }
func (w *lpWriteCloser) Close() error {
	if err := w.stdin.Close(); err != nil {
		return err
	}
	return w.cmd.Wait()
}

// PrintService handles thermal receipt printing for tickets and reports (Windows + macOS).
type PrintService struct{}

// NewPrintService creates a new print service.
func NewPrintService() *PrintService {
	return &PrintService{}
}

// printerSession opens a printer, runs fn, and closes it. Caller does not close.
func (p *PrintService) printerSession(printerName string, fn func(printer escpos.Printer) error) error {
	var printer escpos.Printer
	var err error

	switch runtime.GOOS {
	case "windows":
		printer, err = escpos.NewWindowsPrinter(printerName)
		if err != nil {
			return fmt.Errorf("printer %q: %w", printerName, err)
		}
	default:
		// macOS / linux: use lp -d "<printer_name>" -o raw - (printer name from PRINTER_DEVICE or default)
		name := printerName
		if name == "" || name == "default" {
			name = os.Getenv("PRINTER_DEVICE")
		}
		if name == "" {
			name = "EPSON_TM_T20IV_SP"
		}
		cmd := exec.Command("lp", "-d", name, "-o", "raw", "-")
		stdin, errPipe := cmd.StdinPipe()
		if errPipe != nil {
			return fmt.Errorf("lp stdin: %w", errPipe)
		}
		if err = cmd.Start(); err != nil {
			return fmt.Errorf("lp -d %q: %w", name, err)
		}
		printer = escpos.NewPrinter(&lpWriteCloser{cmd: cmd, stdin: stdin})
		// printer.Close() will close the wrapper, which closes stdin and waits for lp
	}

	defer func() { _ = printer.Close() }()
	return fn(printer)
}

// GetInstalledPrinters returns the list of printer names to use (Windows: system list; macOS: lp printer name from PRINTER_DEVICE or default).
// On macOS, uses lp -d "<name>" -o raw -; PRINTER_DEVICE can set the queue name, else "EPSON_TM_T20IV_SP" is used.
func (p *PrintService) GetInstalledPrinters() ([]string, error) {
	if runtime.GOOS == "windows" {
		list, err := escpos.GetInstalledPrinters()
		if err != nil {
			return nil, fmt.Errorf("get printers: %w", err)
		}
		if len(list) == 0 {
			return nil, fmt.Errorf("no printers installed")
		}
		return list, nil
	}
	name := os.Getenv("PRINTER_DEVICE")
	if name == "" {
		name = "EPSON_TM_T20IV_SP"
	}
	return []string{name}, nil
}

// GetPrinterStatus returns a short status string and any error.
// If the printer can be opened and initialized, returns "ready". Otherwise returns "" and the error
// (e.g. printer offline, no paper, disconnected).
func (p *PrintService) GetPrinterStatus(printerName string) (string, error) {
	err := p.CheckPrinterReady(printerName)
	if err != nil {
		return "", err
	}
	return "ready", nil
}

// CheckPrinterReady verifies the printer is available before printing.
// On Windows uses ESC/POS status (offline, cover, paper, error). On macOS/lp only checks that the connection works.
// Use this before saving tickets so we don't persist a sale if the printer is off or unavailable.
func (p *PrintService) CheckPrinterReady(printerName string) error {
	return p.printerSession(printerName, func(printer escpos.Printer) error {
		offline, err := printer.TransmitOfflineStatus()
		if err != nil {
			return fmt.Errorf("impresora no disponible: %w", err)
		}
		if offline.CoverOpen {
			return fmt.Errorf("impresora: tapa abierta")
		}
		if offline.ErrorOccured {
			return fmt.Errorf("impresora: error de impresora")
		}
		if offline.PrintingStopped {
			return fmt.Errorf("impresora: impresion detenida")
		}
		paper, err := printer.TransmitPaperSensorStatus()
		if err != nil {
			return fmt.Errorf("impresora no disponible: %w", err)
		}
		if paper.RollEnd {
			return fmt.Errorf("impresora: sin papel")
		}
		errStatus, err := printer.TransmitErrorStatus()
		if err != nil {
			return fmt.Errorf("impresora no disponible: %w", err)
		}
		if errStatus.UnRecoverable {
			return fmt.Errorf("impresora: error no recuperable")
		}

		return printer.Initialize()
	})
}

// PrintTicket prints one ticket receipt (id, departure -> destination, time, fare, type).
func (p *PrintService) PrintTicket(printerName string) error {
	return p.printerSession(printerName, func(printer escpos.Printer) error {
		printer.Initialize()

		printer.SetCharacterSize(1, 1)
		printer.Justify(escpos.CenterJustify)
		printer.Println("PRINTING TICKET")

		printer.LF()
		printer.FeedLines(5)
		printer.Cut()
		return nil
	})
}
