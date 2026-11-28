package desktop

import (
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
)

// minNVIDIA is the first NVIDIA driver series with explicit sync on
// Wayland, which WebKitGTK's DMA-BUF renderer needs to draw on that driver.
const minNVIDIA = 555

var nvidiaVersion = regexp.MustCompile(`\s(\d+)\.\d+(?:\.\d+)?\s`)

// SetupRendering picks how WebKitGTK draws pages. Call it before the first
// window opens, as web processes read the environment when they start.
//
// MyGo's "auto" draws on the CPU whenever the NVIDIA driver is loaded, and
// every scroll frame then costs a full-window software paint. A Wayland
// session on an NVIDIA driver with explicit sync composites on the GPU, and
// Skia paints page tiles on the CPU: its GPU painting threads crash inside
// NVIDIA's EGL library. Other hosts keep MyGo's check.
// WEBKIT_DISABLE_DMABUF_RENDERER=1 forces CPU drawing on any host, and a
// WEBKIT_SKIA_ENABLE_CPU_RENDERING the user sets wins.
func SetupRendering() {
	if !waylandSession() || nvidiaMajor() < minNVIDIA {
		mygo.App.SetDMABUFRenderer(mygo.DMABUFRendererAuto)
		return
	}
	if _, set := os.LookupEnv("WEBKIT_SKIA_ENABLE_CPU_RENDERING"); !set {
		os.Setenv("WEBKIT_SKIA_ENABLE_CPU_RENDERING", "1")
	}
	mygo.App.SetDMABUFRenderer(mygo.DMABUFRendererOn)
}

func waylandSession() bool {
	if backend, _, _ := strings.Cut(os.Getenv("GDK_BACKEND"), ","); backend != "" && backend != "*" && backend != "wayland" {
		return false
	}
	return os.Getenv("WAYLAND_DISPLAY") != ""
}

// nvidiaMajor returns the major version of the loaded NVIDIA kernel driver,
// or 0 without one.
func nvidiaMajor() int {
	b, err := os.ReadFile("/proc/driver/nvidia/version")
	if err != nil {
		return 0
	}
	line, _, _ := strings.Cut(string(b), "\n")
	m := nvidiaVersion.FindStringSubmatch(line + " ")
	if m == nil {
		return 0
	}
	major, _ := strconv.Atoi(m[1])
	return major
}
