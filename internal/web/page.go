package web

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"platen/internal/ui/theme"
)

// Message is what a page tells Platen.
type Message struct {
	Kind string `json:"kind"`
	// Message is the sentence of a failure.
	Message string `json:"message"`
	// Href is the web link the user follows.
	Href string `json:"href"`
	// Text is the code a copy button copies.
	Text string `json:"text"`
	// Line is the source line of a double-clicked block, from 1.
	Line int `json:"line"`
	// State holds the page's state message, as page and zoom.
	State map[string]any `json:"-"`
}

// Page is a page in a web view of its own.
type Page struct {
	win  *mygo.Window
	view *mygo.WebView

	// OnMessage gets the page's messages on the main thread, but links,
	// which the page's owner opens through OnLink.
	OnMessage func(m Message)
	// OnLink opens a web link the user follows in the page.
	OnLink func(href string)

	mu      sync.Mutex
	urls    []string
	style   string
	palette string
	loaded  chan struct{}
	// closed ends calls that wait for the page to load.
	closed    chan struct{}
	closeOnce sync.Once
	// err is why the page or its script did not load.
	err error
	// taking is true while a take of the page's messages runs, and again
	// when the title changed during it.
	taking, again bool
	// ready is set on the main thread by the page's first ready message,
	// and focused once the page took the keyboard.
	ready, focused bool
}

// Open starts the page name, such as "docx", in a web view of win: the
// blank page, then the script name.js. The web view shows the background
// color until the page paints.
func Open(win *mygo.Window, name string, background ui.Color) (*Page, error) {
	view, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: cssColor(background),
		Page:            mygo.PageOptions{Untrusted: true},
	})
	if err != nil {
		return nil, err
	}
	p := &Page{win: win, view: view, loaded: make(chan struct{}), closed: make(chan struct{})}
	pg := view.Page()
	pg.OnPageTitleUpdated(func(e *mygo.TitleEvent) {
		e.PreventDefault()
		p.title()
	})
	pg.OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
	var once sync.Once
	pg.OnDidFinishLoad(func() {
		once.Do(func() {
			go func() {
				if _, err := p.eval(`return import("/` + name + `.js").then(() => true)`); err != nil {
					p.err = err
				}
				close(p.loaded)
			}()
		})
	})
	pg.OnDidFailLoad(func(e *mygo.LoadError) {
		once.Do(func() {
			p.err = e
			close(p.loaded)
		})
	})
	if err := pg.LoadURL(origin + "/page.html"); err != nil {
		view.Destroy()
		return nil, err
	}
	return p, nil
}

// title takes the page's messages: the page changes its title when
// messages wait. WebKit can report several quick changes as one, and one
// take gets every message that waits.
func (p *Page) title() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.taking {
		p.again = true
		return
	}
	p.taking = true
	go p.take()
}

// take runs off the main thread until no title change came during it.
func (p *Page) take() {
	for {
		got, err := p.eval("return platenMessages()")
		if s, ok := got.(string); ok && err == nil {
			p.deliver(s)
		}
		p.mu.Lock()
		if err != nil || !p.again {
			p.taking = false
			p.mu.Unlock()
			return
		}
		p.again = false
		p.mu.Unlock()
	}
}

// deliver hands the messages of the JSON list list to the page's owner on
// the main thread, in order.
func (p *Page) deliver(list string) {
	var raws []json.RawMessage
	if json.Unmarshal([]byte(list), &raws) != nil {
		return
	}
	for _, raw := range raws {
		var m Message
		json.Unmarshal(raw, &m)
		if m.Kind == "state" {
			json.Unmarshal(raw, &m.State)
		}
		if m.Kind == "ready" {
			p.win.Update(func() { p.ready = true })
		}
		if m.Kind == "link" {
			if p.OnLink != nil && (strings.HasPrefix(m.Href, "https://") || strings.HasPrefix(m.Href, "http://")) {
				p.win.Update(func() { p.OnLink(m.Href) })
			}
			continue
		}
		if p.OnMessage != nil {
			p.win.Update(func() { p.OnMessage(m) })
		}
	}
}

// View is the page's web view.
func (p *Page) View() *mygo.WebView { return p.view }

// Show draws the page's web view. With keyboard, the page takes the
// keyboard once it is ready, so its keys and the app's shortcuts work
// before the user clicks it. MyGo 0.10 on GTK leaves the window with no
// focused widget when a window's first web view opens before the window is
// active, and the window then drops every key.
func (p *Page) Show(c *ui.Context, keyboard bool) ui.Element {
	el := ui.WebView(c, p.view)
	if keyboard && p.ready && !p.focused {
		p.focused = true
		p.view.Focus()
	}
	return el
}

// Theme gives the page the colors and fonts of t, the tokens the native
// UI draws with, and palette, whose light variant prints. It is cheap to
// call on every frame.
func (p *Page) Theme(palette string, t *theme.Tokens) {
	css := themeCSS(t)
	p.mu.Lock()
	same := css == p.style
	p.style, p.palette = css, palette
	p.mu.Unlock()
	if !same {
		go p.applyTheme(css)
	}
}

func (p *Page) applyTheme(css string) {
	p.Call("document.documentElement.style.cssText = " + quote(css))
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Call runs code in the page once its script loaded and returns its result,
// with promises awaited. Call it off the main thread.
func (p *Page) Call(code string) (any, error) {
	select {
	case <-p.loaded:
	case <-p.closed:
		return nil, errClosed
	}
	if p.err != nil {
		return nil, p.err
	}
	return p.eval(code)
}

var errClosed = errors.New("the page closed")

// eval runs code in the page, and gives up when the page closes first.
func (p *Page) eval(code string) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-p.closed:
			cancel()
		case <-ctx.Done():
		}
	}()
	select {
	case <-p.closed:
		return nil, errClosed
	default:
	}
	if p.view.IsDestroyed() {
		return nil, errClosed
	}
	return p.view.Page().EvalContext(ctx, code)
}

// Invoke calls the function name of window.platen with args, encoded as
// JSON. Call it off the main thread.
func (p *Page) Invoke(name string, args ...any) (any, error) {
	parts := make([]string, len(args))
	for i, a := range args {
		b, err := json.Marshal(a)
		if err != nil {
			return nil, err
		}
		parts[i] = string(b)
	}
	return p.Call("return platen." + name + "(" + strings.Join(parts, ",") + ")")
}

// Serve is ServeFile for this page: the URL ends with the page.
func (p *Page) Serve(path string) string { return p.keep(ServeFile(path)) }

// ServeBytes is ServeBytes for this page.
func (p *Page) ServeBytes(data []byte, name string) string { return p.keep(ServeBytes(data, name)) }

func (p *Page) keep(u string) string {
	p.mu.Lock()
	p.urls = append(p.urls, u)
	p.mu.Unlock()
	return u
}

// Release stops serving what the page was given.
func (p *Page) Release() {
	p.mu.Lock()
	urls := p.urls
	p.urls = nil
	p.mu.Unlock()
	Drop(urls)
}

// PrintToPDF lays the page's document out for paper with its print
// function, at scale percent, and prints it to a PDF.
// It prints in the light variant of the palette.
func (p *Page) PrintToPDF(scale int, opts mygo.PDFOptions, args ...any) ([]byte, error) {
	p.mu.Lock()
	shown, palette := p.style, p.palette
	p.mu.Unlock()
	p.applyTheme(themeCSS(Light(palette)))
	defer func() {
		p.Invoke("endPrint")
		if shown != "" {
			p.applyTheme(shown)
		}
	}()
	if _, err := p.Invoke("print", append([]any{scale}, args...)...); err != nil {
		return nil, err
	}
	return p.view.Page().PrintToPDF(opts)
}

// Close ends the page and its web view.
func (p *Page) Close() {
	p.closeOnce.Do(func() {
		close(p.closed)
		p.Release()
		p.view.Destroy()
	})
}

// PrintLayout prints a layout of the print page to a PDF, in palette.
// layout gets the page to serve the files it names, and returns what
// print.ts reads.
func PrintLayout(win *mygo.Window, palette string, layout func(p *Page) any) func(scale int, opts mygo.PDFOptions) ([]byte, error) {
	return func(scale int, opts mygo.PDFOptions) ([]byte, error) {
		p, err := Open(win, "print", ui.RGB(255, 255, 255))
		if err != nil {
			return nil, err
		}
		defer p.Close()
		p.Theme(palette, Light(palette))
		return p.PrintToPDF(scale, opts, layout(p))
	}
}
