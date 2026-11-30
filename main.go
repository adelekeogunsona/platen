package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"

	"platen/internal/desktop"
	"platen/internal/files"
	"platen/internal/prefs"
	"platen/internal/shell"
	imageview "platen/internal/viewers/image"
	"platen/internal/viewers/latex"
	"platen/internal/viewers/markdown"
	"platen/internal/viewers/office"
	"platen/internal/viewers/pdf"
	"platen/internal/viewers/svg"
	"platen/internal/viewers/text"
	"platen/internal/web"
)

func main() {
	desktop.SetupRendering()
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	if err := mygo.Protocol.Handle(web.Scheme, web.Handler()); err != nil {
		log.Fatal(err)
	}

	wd, _ := os.Getwd()
	desk := desktop.New(os.Args[1:], wd)
	app := shell.New(desk, prefs.Load())
	shell.Register(files.KindText, text.Open)
	shell.Register(files.KindImage, imageview.Open)
	shell.Register(files.KindSVG, svg.Open)
	shell.Register(files.KindMarkdown, markdown.Open)
	shell.Register(files.KindPDF, pdf.Open)
	shell.Register(files.KindTeX, latex.Open)
	shell.Register(files.KindDOCX, office.OpenDOCX)
	shell.Register(files.KindPPTX, office.OpenPPTX)

	mygo.App.WhenReady(app.Start)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
