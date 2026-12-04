package desktop

import (
	"errors"
	"os/exec"
	"strings"
)

// PrintsToPrinters is true: Platen sends PDF files to CUPS printers.
const PrintsToPrinters = true

// listPrinters lists the CUPS destinations of macOS with lpstat.
func listPrinters() []Printer {
	out, err := exec.Command("/usr/bin/lpstat", "-e").Output()
	if err != nil {
		return []Printer{}
	}
	def := ""
	if d, err := exec.Command("/usr/bin/lpstat", "-d").Output(); err == nil {
		if _, name, ok := strings.Cut(strings.TrimSpace(string(d)), ": "); ok {
			def = name
		}
	}
	printers := []Printer{}
	for name := range strings.FieldsSeq(string(out)) {
		if p := (Printer{Name: name, Default: name == def}); p.Default {
			printers = append([]Printer{p}, printers...)
		} else {
			printers = append(printers, p)
		}
	}
	return printers
}

// printFile sends the file at path to printer with lp, under the job
// name title, with the CUPS options.
func printFile(printer, path, title string, options map[string]string) error {
	args := []string{"-d", printer, "-t", title}
	for k, v := range options {
		args = append(args, "-o", k+"="+v)
	}
	out, err := exec.Command("/usr/bin/lp", append(args, "--", path)...).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}
