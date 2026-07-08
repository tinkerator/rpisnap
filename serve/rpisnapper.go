// Program rpisnapper is a webserver for the RPi camera. It runs a
// co-packaged python program to take pictures and serves them up as
// photos.
package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"text/template"
	"time"

	"zappem.net/pub/debug/vars"
	"zappem.net/pub/net/rpisnap"
)

//go:embed js/rpc.js
var jsRPC []byte

var homePage = template.Must(template.New("home").Parse(`<html>
<head>
  <title>RPi Camera Server</title>
  <script src="/js/rpc.js"></script>
</head>
<body>
Snaps so far: {{.Snaps}} since {{.Started}} at {{.FPS}} FPS.
<br>
Focus (10cm-200cm):
<input type="range" min="10" max="200" value="{{.Focus}}" step="1" id="depth">
<span id="focus"></span>
<br>
Exposure (1ms-40ms):
<input type="range" min="1" max="40" value="{{.Exposure}}" step="1" id="shutter">
<span id="exposure"></span>
<br>
Gain (1-8):
<input type="range" min="1" max="8" value="{{.Gain}}" step="0.1" id="yield">
<span id="gain"></span>
<br>
<img width="90%" id="refreshHere" src="image.jpg" style="transform: rotate(180deg);"/>
<script>
var im = document.getElementById('refreshHere');
setInterval(function() {
  im.src = "image.jpg?t=" + Date.now();
}, 500);
var slider = document.getElementById('depth');
var focus = document.getElementById('focus');
slider.oninput = function() { focus.innerText = this.value; }
slider.onchange = function() {
  rpc({Cmd:'focus', Value:100.0/Number(this.value)}, cmdStatus);
}
focus.innerText = slider.value;
var shutter = document.getElementById('shutter');
var exposure = document.getElementById('exposure');
shutter.oninput = function() { exposure.innerText = this.value; }
shutter.onchange = function() {
  rpc({Cmd:'exposure', Value:Number(this.value)}, cmdStatus);
}
exposure.innerText = shutter.value;
yield.oninput = function() { gain.innerText = this.value; }
yield.onchange = function() {
  rpc({Cmd:'gain', Value:Number(this.value)}, cmdStatus);
}
exposure.innerText = shutter.value;
function cmdStatus(req, resp) {
  if (resp.Error) {
    console.log("received error: ", resp.Error)
  }
}
</script>
</body>
`))

// Lower this to take a picture
const snap = 4

// Observe this lowered to obtain picture
const ready = 18

// vars data names
const vSnaps = "snaps"

var (
	debug    = flag.Bool("debug", false, "more verbose output")
	pyBin    = flag.String("py", "./rpisnap.py", "location of camera helper")
	imFile   = flag.String("image", "/run/user/1000/image.jpg", "path name for image file")
	period   = flag.Duration("period", 200*time.Millisecond, "time interval between camera snaps")
	addr     = flag.String("addr", ":80", "web serving address")
	focus    = flag.Float64("focus", 50.0, "manual focus of camera (cm)")
	exposure = flag.Int("exposure", 30, "exposure time (ms)")
	gain     = flag.Float64("gain", 2, "selected gain value for camera (1-8)")

	m         = vars.New()
	progStart = time.Now()
	mu        sync.Mutex
	latest    []byte
	sinceWhen time.Time
	fNow      float64
	expNow    int
	gainNow   float64
	command   = make(chan string)
)

type State struct {
	// Number of pictures requested so far.
	Snaps float64
	// When program started
	Started string
	// Frames per second so far.
	FPS float64
	// Focus is the number of cm away to focus at.
	Focus float64
	// Exposure is the number of ms to expose the picture.
	Exposure int
	// Gain is the gain value (1-8).
	Gain float64
}

func RPC(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/rpc" {
		m.Add("rpc-requests-bad", 1)
		http.Error(w, "Unsupported RPC endpoint", http.StatusNotImplemented)
		return
	}

	m.Add("rpc-requests", 1)
	var req rpisnap.Request
	var resp rpisnap.Response

	j := r.FormValue("rpc")
	if err := json.Unmarshal([]byte(j), &req); err != nil {
		resp.Error = err.Error()
	} else {
		switch req.Cmd {
		case "wait": // wait for a new picture to be received
			when := time.Now()
			mu.Lock()
			for when.After(sinceWhen) {
				mu.Unlock()
				time.Sleep(50 * time.Millisecond)
				mu.Lock()
			}
			mu.Unlock()
		case "focus":
			val := req.Value
			if val <= 100 && val >= 0.5 {
				mu.Lock()
				fNow = 100.0 / val
				mu.Unlock()
				go func() {
					command <- fmt.Sprint("focus ", val)
				}()
			} else {
				resp.Error = "bad focus, expect [0.5,100]"
			}
		case "exposure":
			val := int(req.Value)
			if val > 0 && val <= 40 {
				mu.Lock()
				expNow = val
				mu.Unlock()
				go func() {
					command <- fmt.Sprint("shutter ", val*1000)
				}()
			} else {
				resp.Error = "bad exposure, expect [1,200]"
			}
		case "gain":
			val := req.Value
			if val <= 100 && val >= 0.5 {
				mu.Lock()
				fNow = 100.0 / val
				mu.Unlock()
				go func() {
					command <- fmt.Sprint("gain ", val)
				}()
			} else {
				resp.Error = "bad gain, expect [0.5,100]"
			}
		default:
			resp.Error = "unknown command"
		}
	}
	d, _ := json.Marshal(resp)
	w.Write(d)
}

// snarf grabs a photo at a fixed rate.
func snarf(ctx context.Context, sIn io.WriteCloser, sOut io.ReadCloser) {
	defer sIn.Close()
	tick := time.NewTicker(*period)
	scanner := bufio.NewScanner(sOut)
	for scanner.Scan() {
		if scanner.Text() == "ready" {
			break
		}
		if *debug {
			log.Printf("ignored: %q", scanner.Text())
		}
	}
	for {
		var since time.Time
		newSnap := false
		select {
		case since = <-tick.C:
			fmt.Fprintln(sIn, "snap")
			newSnap = true
			m.Add(vSnaps, 1)
		case line := <-command:
			fmt.Fprintln(sIn, line)
		case <-ctx.Done():
			return
			// other commands here.
		}
		for scanner.Scan() {
			if scanner.Text() == "done" {
				break
			}
			if *debug {
				log.Printf("ignored: %q", scanner.Text())
			}
		}
		if newSnap {
			mu.Lock()
			latest, _ = os.ReadFile(*imFile)
			sinceWhen = since
			mu.Unlock()
		}
	}
}

func monitor(ctx context.Context) {
	ticks := time.NewTicker(1 * time.Minute)
	defer ticks.Stop()
	warned := false
	lastCount := m.Get(vSnaps)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks.C:
			this := m.Get(vSnaps)
			if this != lastCount {
				lastCount = this
				break
			}
			if !warned {
				log.Printf("camera stuck taking snap %.0v", this)
				warned = true
			}
		}
	}
}

func main() {
	flag.Parse()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	m.Set("started", progStart.String())
	m.Set(vSnaps, 0)

	fNow = *focus
	expNow = *exposure
	gainNow = *gain

	cmd := exec.Command(*pyBin, fmt.Sprintf("--focus=%.2f", 100 / *focus))
	sIn, err := cmd.StdinPipe()
	if err != nil {
		log.Fatalf("failed to create stdin pipe: %v", err)
	}
	sOut, err := cmd.StdoutPipe()
	if err != nil {
		log.Fatalf("failed to create stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		log.Fatalf("unable to start %q: %v", *pyBin, err)
	}
	defer cmd.Wait()
	defer cmd.Process.Signal(syscall.SIGTERM)

	h1 := func(w http.ResponseWriter, _ *http.Request) {
		n, _ := m.GetNumber(vSnaps)

		mu.Lock()
		data := State{
			Snaps:    n,
			Started:  progStart.String(),
			FPS:      math.Trunc(10*n*float64(time.Second)/float64(time.Now().Sub(progStart))) / 10,
			Focus:    fNow,
			Exposure: expNow,
			Gain:     gainNow,
		}
		mu.Unlock()
		homePage.Execute(w, data)
	}
	h2 := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mu.Lock()
		this := latest
		mu.Unlock()
		w.Write(this)
	}
	h3 := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Content-Type", "text/javascript")
		w.Write(jsRPC)
	}

	go snarf(ctx, sIn, sOut)
	go monitor(ctx)

	http.HandleFunc("/", h1)
	http.HandleFunc("/image.jpg", h2)
	http.HandleFunc("/js/rpc.js", h3)
	http.HandleFunc("/rpc", RPC)

	log.Fatal(http.ListenAndServe(*addr, nil))
}
