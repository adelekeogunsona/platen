package desktop

import (
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

// PrintsToPrinters is true: Platen sends PDF files to CUPS printers.
const PrintsToPrinters = true

// gtkPrint holds the GTK functions that list the printers and send PDF
// files to them. Use them on the main thread.
var gtkPrint struct {
	once sync.Once
	err  error

	settingsNew       func() uintptr
	settingsSet       func(settings uintptr, key, value string)
	connect           func(instance uintptr, signal string, handler, data, destroy uintptr, flags uint32) uintptr
	unref             func(object uintptr)
	enumeratePrinters func(fn, data, destroy uintptr, wait bool)
	printerName       func(printer uintptr) string
	printerIsVirtual  func(printer uintptr) bool
	printerIsDefault  func(printer uintptr) bool
	objectRef         func(object uintptr) uintptr
	errorFree         func(gerr uintptr)
	jobNew            func(title string, printer, settings, setup uintptr) uintptr
	jobSetSource      func(job uintptr, filename string, gerr *uintptr) bool
	jobSend           func(job, callback, data, destroy uintptr)

	visitPrinter, listed, jobSent uintptr
	// fileJobs maps a print job of a PDF file to its result.
	fileJobs map[uintptr]chan error
	// enumerations are the running printer enumerations by id, the data
	// their callbacks get.
	enumerations map[uintptr]*enumeration
	nextID       uintptr
}

// enumeration collects the printers that one gtk_enumerate_printers call
// finds. done receives them when it ends, unless the caller stopped
// waiting: then the printers are released.
type enumeration struct {
	found     []foundPrinter
	done      chan []foundPrinter
	abandoned bool
}

// foundPrinter is a printer with a reference to its GtkPrinter.
type foundPrinter struct {
	Printer
	ptr uintptr
}

func loadGTKPrint() error {
	gtkPrint.once.Do(func() {
		lib, err := webkitLib()
		if err != nil {
			gtkPrint.err = err
			return
		}
		g := &gtkPrint
		purego.RegisterLibFunc(&g.settingsNew, lib, "gtk_print_settings_new")
		purego.RegisterLibFunc(&g.settingsSet, lib, "gtk_print_settings_set")
		purego.RegisterLibFunc(&g.connect, lib, "g_signal_connect_data")
		purego.RegisterLibFunc(&g.unref, lib, "g_object_unref")
		purego.RegisterLibFunc(&g.enumeratePrinters, lib, "gtk_enumerate_printers")
		purego.RegisterLibFunc(&g.printerName, lib, "gtk_printer_get_name")
		purego.RegisterLibFunc(&g.printerIsVirtual, lib, "gtk_printer_is_virtual")
		purego.RegisterLibFunc(&g.printerIsDefault, lib, "gtk_printer_is_default")
		purego.RegisterLibFunc(&g.objectRef, lib, "g_object_ref")
		purego.RegisterLibFunc(&g.errorFree, lib, "g_error_free")
		purego.RegisterLibFunc(&g.jobNew, lib, "gtk_print_job_new")
		purego.RegisterLibFunc(&g.jobSetSource, lib, "gtk_print_job_set_source_file")
		purego.RegisterLibFunc(&g.jobSend, lib, "gtk_print_job_send")

		g.fileJobs = map[uintptr]chan error{}
		g.enumerations = map[uintptr]*enumeration{}
		g.visitPrinter = purego.NewCallback(func(printer, id uintptr) bool {
			if e := g.enumerations[id]; e != nil && !g.printerIsVirtual(printer) {
				p := Printer{Name: g.printerName(printer), Default: g.printerIsDefault(printer)}
				e.found = append(e.found, foundPrinter{Printer: p, ptr: g.objectRef(printer)})
			}
			return false
		})
		g.listed = purego.NewCallback(func(id uintptr) {
			e := g.enumerations[id]
			delete(g.enumerations, id)
			switch {
			case e == nil:
			case e.abandoned:
				for _, p := range e.found {
					g.unref(p.ptr)
				}
			default:
				e.done <- e.found
			}
		})
		g.jobSent = purego.NewCallback(func(job, _, gerr uintptr) {
			done := g.fileJobs[job]
			delete(g.fileJobs, job)
			var err error
			if gerr != 0 {
				err = errors.New(gerrorMessage(gerr))
			}
			g.unref(job)
			if done != nil {
				done <- err
			}
		})
	})
	return gtkPrint.err
}

// gerrorMessage reads the message of a GError: its domain, its code, then
// the message.
func gerrorMessage(gerr uintptr) string {
	if gerr == 0 {
		return "The printer stopped the job."
	}
	text := *(*unsafe.Pointer)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&gerr)), 8))
	if text == nil {
		return "The printer stopped the job."
	}
	n := 0
	for *(*byte)(unsafe.Add(text, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(text), n))
}

// findPrinters lists the printers of the system. The main loop keeps
// running while the print backends answer. Release the result with
// releasePrinters.
func findPrinters() ([]foundPrinter, error) {
	e := &enumeration{done: make(chan []foundPrinter, 1)}
	var id uintptr
	var err error
	mygo.RunOnMain(func() {
		if err = loadGTKPrint(); err != nil {
			return
		}
		g := &gtkPrint
		g.nextID++
		id = g.nextID
		g.enumerations[id] = e
		g.enumeratePrinters(g.visitPrinter, id, g.listed, false)
	})
	if err != nil {
		return nil, err
	}
	select {
	case list := <-e.done:
		return list, nil
	case <-time.After(8 * time.Second):
		var list []foundPrinter
		mygo.RunOnMain(func() {
			// The enumeration may end in between: then its printers are here.
			select {
			case list = <-e.done:
			default:
				e.abandoned = true
			}
		})
		releasePrinters(list)
		return nil, errors.New("The printers took too long to answer.")
	}
}

func releasePrinters(list []foundPrinter) {
	if len(list) == 0 {
		return
	}
	mygo.RunOnMain(func() {
		for _, p := range list {
			gtkPrint.unref(p.ptr)
		}
	})
}

func listPrinters() []Printer {
	list, err := findPrinters()
	if err != nil {
		return []Printer{}
	}
	defer releasePrinters(list)
	printers := []Printer{}
	for _, p := range list {
		if p.Default {
			printers = append([]Printer{p.Printer}, printers...)
		} else {
			printers = append(printers, p.Printer)
		}
	}
	return printers
}

// printFile sends the file at path to the named printer as it is, with
// CUPS options such as copies and page-ranges, and waits until the
// printer has the job.
func printFile(name, path, title string, options map[string]string) error {
	list, err := findPrinters()
	if err != nil {
		return err
	}
	defer releasePrinters(list)
	var printer uintptr
	for _, p := range list {
		if p.Name == name {
			printer = p.ptr
		}
	}
	if printer == 0 {
		return fmt.Errorf("Platen could not find the printer %s.", name)
	}
	done := make(chan error, 1)
	mygo.RunOnMain(func() {
		g := &gtkPrint
		settings := g.settingsNew()
		// GTK passes settings named cups-* to CUPS as job options.
		for k, v := range options {
			g.settingsSet(settings, "cups-"+k, v)
		}
		job := g.jobNew(title, printer, settings, 0)
		g.unref(settings)
		var gerr uintptr
		if !g.jobSetSource(job, path, &gerr) {
			err = errors.New(gerrorMessage(gerr))
			if gerr != 0 {
				g.errorFree(gerr)
			}
			g.unref(job)
			return
		}
		g.fileJobs[job] = done
		g.jobSend(job, g.jobSent, 0, 0)
	})
	if err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Minute):
		return errors.New("Printing took longer than 10 minutes.")
	}
}
