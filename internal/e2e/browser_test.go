package e2e

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// readyDrawn is the signal that the dashboard sets on its own root when it has drawn: data-ready.
const readyDrawn = `document.documentElement.dataset.ready !== undefined`

// pageDeadline is how long a page may take to give its signal. It is a limit for a page that never gives it, and no
// part of a passing run, which goes on the moment the signal comes.
const pageDeadline = 90 * time.Second

// chromeFlags keep the browser to the page: no profile of a person, no network, no update, no background work, and no
// window. The pages are files, so a name that does not resolve costs them nothing. Chrome keeps a spare renderer ready
// for the next tab, and since each page has a browser context of its own, which no spare can serve, every spare was
// started for nothing: a sixth of what a page cost.
var chromeFlags = []string{
	"--headless", "--disable-gpu", "--remote-debugging-pipe", "--no-first-run", "--no-default-browser-check",
	"--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-extensions",
	"--disable-default-apps", "--disable-breakpad", "--disk-cache-size=1", "--media-cache-size=1", "--mute-audio", "--host-resolver-rules=MAP * ~NOTFOUND",
	"--disable-features=SpareRendererForSitePerProcess",
}

// devtools talks the DevTools protocol with a browser over a pipe: one JSON message at a time, each ended by a NUL.
type devtools struct {
	out  *os.File
	in   *os.File
	read *bufio.Reader
	next int
	// wait is how long a call may wait for its answer.
	wait    time.Duration
	cmd     *exec.Cmd
	profile string
}

// send makes one call and returns its result. A message that is not the answer to it is an event, and is passed over.
func (d *devtools) send(session, method string, params any) (json.RawMessage, error) {
	d.next++
	msg, err := json.Marshal(map[string]any{"id": d.next, "sessionId": session, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	if _, err := d.out.Write(append(msg, 0)); err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	_ = d.in.SetReadDeadline(time.Now().Add(d.wait))
	for {
		line, err := d.read.ReadBytes(0)
		if err != nil {
			return nil, fmt.Errorf("%s: the browser said nothing more: %w", method, err)
		}
		var got struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct{ Message string }
		}
		if json.Unmarshal(bytes.TrimRight(line, "\x00"), &got) != nil || got.ID != d.next {
			continue
		}
		if got.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, got.Error.Message)
		}
		return got.Result, nil
	}
}

// evaluate runs an expression in the page, waits for the promise that it returns, and gives back its string.
func (d *devtools) evaluate(session, expr string) (string, error) {
	raw, err := d.send(session, "Runtime.evaluate", map[string]any{"expression": expr, "awaitPromise": true, "returnByValue": true})
	if err != nil {
		return "", err
	}
	var res struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
		Exception *struct{ Text string } `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", err
	}
	if res.Exception != nil {
		return "", errors.New("the page threw: " + res.Exception.Text)
	}
	return res.Result.Value, nil
}

// startBrowser starts Chrome with a pipe to its protocol, in a group of its own so that the whole browser can be
// ended at once, and a profile folder of its own.
func startBrowser(path string) (*devtools, error) {
	toBrowser, fromHere, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	fromBrowser, toHere, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	profile, err := os.MkdirTemp("", "pmo-chrome-")
	if err != nil {
		return nil, err
	}
	args := append([]string{"--user-data-dir=" + profile}, chromeFlags...)
	cmd := start("", "", path, args...)
	cmd.ExtraFiles = []*os.File{toBrowser, toHere} // the browser reads file 3 and writes file 4
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = cmd.Start()
	_ = toBrowser.Close()
	_ = toHere.Close()
	if err != nil {
		_ = fromHere.Close()
		_ = fromBrowser.Close()
		_ = os.RemoveAll(profile)
		return nil, fmt.Errorf("chrome: %w", err)
	}
	return &devtools{out: fromHere, in: fromBrowser, read: bufio.NewReader(fromBrowser), wait: pageDeadline + 30*time.Second, cmd: cmd, profile: profile}, nil
}

// end closes the browser. It is asked to close, so that its helpers stop writing to the profile; it is ended with its
// whole group when it does not close in time, since its teardown can run out under load, and a check has nothing to
// learn from that. The profile is a temp folder that is removed as well as it can be.
func (d *devtools) end() {
	d.wait = 5 * time.Second
	_, _ = d.send("", "Browser.close", nil)
	stopped := make(chan struct{})
	go func() { _ = d.cmd.Wait(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
		<-stopped
	}
	_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL) // helpers that are left
	_ = d.out.Close()
	_ = d.in.Close()
	_ = os.RemoveAll(d.profile)
}

// The checkpoint still opens real pages and checks their safety and layout.
// Keep the exhaustive panel and viewport matrix for a focused or full run.
func browserMatrix(t *testing.T) {
	t.Helper()
	extended(t, "browser panel and viewport matrix")
	skipPackedDOM(t)
}

// Mixed tests can check the packed store before skipping a redundant DOM read.
func skipPackedDOM(t *testing.T) {
	t.Helper()
	skipIfPacked(t, "dashboard DOM behavior does not depend on the store format")
}

// dumpDOM runs the page in a headless browser, which shows no window, and returns the page as it stands once it has
// drawn.
func dumpDOM(t *testing.T, page, hash string) string {
	t.Helper()
	return dumpDOMWhen(t, page, hash, readyDrawn)
}

// dumpDOMWhen is dumpDOM for a page that has more to do than draw: ready is a JavaScript expression that holds when
// the page is done, such as the result that a script injected into it writes.
func dumpDOMWhen(t *testing.T, page, hash, ready string) string {
	t.Helper()
	skipPackedDOM(t)
	return renderPage(t, page, hash, "1440,900", ready)
}

// runDashboardDOMSized runs the page in a window of the given width and height, such as "390,844" for a phone, once it
// has drawn and ready, if it is not empty, holds.
func runDashboardDOMSized(t *testing.T, page, hash, size, ready string) string {
	t.Helper()
	return renderPage(t, page, hash, size, "("+readyDrawn+") && ("+ready+")")
}

var chromeSlots = make(chan struct{}, 4)

// idleBrowsers holds the browsers that no page uses now. Starting Chrome costs far more than a page in it, so a
// browser serves one page after another, and each page gets a browser context of its own: a fresh profile in memory,
// with no cache, storage or cookie of an earlier page.
var idleBrowsers = make(chan *devtools, cap(chromeSlots))

// takeBrowser gives a browser that no other page uses: an idle one that still answers, or a new one.
func takeBrowser(t *testing.T) *devtools {
	t.Helper()
	path := chrome(t)
	for {
		select {
		case d := <-idleBrowsers:
			if d.alive() {
				return d
			}
			d.end()
			continue
		default:
		}
		break
	}
	d, err := startBrowser(path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// alive reports whether the browser still answers. A browser that died while it was idle is replaced, so that a page
// never fails for what became of the browser after the page before it.
func (d *devtools) alive() bool {
	wait := d.wait
	d.wait = 5 * time.Second
	defer func() { d.wait = wait }()
	_, err := d.send("", "Browser.getVersion", nil)
	return err == nil
}

// endBrowsers closes every idle browser, all at once, when the tests are over.
func endBrowsers() {
	var wg sync.WaitGroup
	for {
		select {
		case d := <-idleBrowsers:
			wg.Go(d.end)
		default:
			wg.Wait()
			return
		}
	}
}

// open makes a tab of the given size at the page, in a browser context of its own, and returns the context and the
// session that talks to the tab.
func (d *devtools) open(page, size string) (string, string, error) {
	var w, h int
	if _, err := fmt.Sscanf(size, "%d,%d", &w, &h); err != nil {
		return "", "", fmt.Errorf("size %q: %w", size, err)
	}
	var made struct {
		BrowserContextID string `json:"browserContextId"`
		TargetID         string `json:"targetId"`
		SessionID        string `json:"sessionId"`
	}
	if err := d.call("", "Target.createBrowserContext", map[string]any{}, &made); err != nil {
		return "", "", err
	}
	tab := map[string]any{"url": "about:blank", "browserContextId": made.BrowserContextID}
	if err := d.call("", "Target.createTarget", tab, &made); err != nil {
		return made.BrowserContextID, "", err
	}
	if err := d.call("", "Target.attachToTarget", map[string]any{"targetId": made.TargetID, "flatten": true}, &made); err != nil {
		return made.BrowserContextID, "", err
	}
	if _, err := d.send(made.SessionID, "Emulation.setDeviceMetricsOverride", map[string]any{"width": w, "height": h, "deviceScaleFactor": 1, "mobile": false}); err != nil {
		return made.BrowserContextID, "", err
	}
	_, err := d.send(made.SessionID, "Page.navigate", map[string]any{"url": page})
	return made.BrowserContextID, made.SessionID, err
}

// call makes one call and reads its result into into.
func (d *devtools) call(session, method string, params, into any) error {
	raw, err := d.send(session, method, params)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

// waitScript waits until the page itself says that it is done: its load has finished and the signal holds, then two
// frames are drawn, so that what the page lays out after its first draw is laid out. It answers "ok", or what the page
// looked like when the time ran out.
func waitScript(ready string) string {
	return `(async () => {
  const give = ` + fmt.Sprint(pageDeadline.Milliseconds()) + `, start = Date.now();
  const done = () => document.readyState === "complete" && Boolean(` + ready + `);
  while (!done()) {
    if (Date.now() - start > give) { return "no signal in " + give + " ms: readyState " + document.readyState + ", " + document.documentElement.outerHTML.length + " bytes"; }
    await new Promise((r) => setTimeout(r, 20));
  }
  const frame = () => new Promise((r) => { requestAnimationFrame(r); setTimeout(r, 1000); });
  await frame(); await frame();
  return "ok";
})()`
}

// pageLoad is one load of a page, which every check of the same page shares.
type pageLoad struct {
	once sync.Once
	dom  string
	by   string
}

// pageLoads holds the loads of the run, by the page, the bytes of its file, the hash, the size and the signal.
var pageLoads = struct {
	sync.Mutex
	by map[string]*pageLoad
}{by: map[string]*pageLoad{}}

// renderPage opens the page in a headless browser of the given size, which shows no window, waits for the signal of
// the page, and returns the page as it stands then. ready is an expression that holds when the page is done.
//
// The page loads nothing but its own file, so the same file opened at the same hash, size and signal gives the same
// page: the checks that ask for it again share one load. A tenth of the loads of a run were such repeats, and a load
// costs a renderer process.
func renderPage(t *testing.T, page, hash, size, ready string) string {
	t.Helper()
	chrome(t)
	data, err := os.ReadFile(filepath.Clean(page))
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("%s\x00%x\x00%s\x00%s\x00%s", page, sha256.Sum256(data), hash, size, ready)
	pageLoads.Lock()
	load := pageLoads.by[key]
	if load == nil {
		load = &pageLoad{}
		pageLoads.by[key] = load
	}
	pageLoads.Unlock()
	load.once.Do(func() {
		load.by = t.Name()
		load.dom = loadPage(t, page, hash, size, ready)
	})
	if load.dom == "" {
		t.Fatalf("the load of the page #%s failed in %s", hash, load.by)
	}
	return load.dom
}

// loadPage opens the page in a browser and returns the page once it has given its signal.
func loadPage(t *testing.T, page, hash, size, ready string) string {
	t.Helper()
	chromeSlots <- struct{}{}
	defer func() { <-chromeSlots }()
	d := takeBrowser(t)
	done := false
	defer func() {
		if done {
			idleBrowsers <- d
		} else {
			d.end() // a browser that failed a page serves no other
		}
	}()
	context, session, err := d.open("file://"+page+"#"+hash, size)
	if err != nil {
		t.Fatalf("chrome: %v", err)
	}
	said, err := d.evaluate(session, waitScript(ready))
	if err != nil || said != "ok" {
		t.Fatalf("the page gave no signal (%s): %s %v", ready, said, err)
	}
	dom, err := d.evaluate(session, `"<!DOCTYPE html>" + document.documentElement.outerHTML`)
	if err != nil || !strings.Contains(dom, "<html") {
		t.Fatalf("chrome gave no page: %v", err)
	}
	if _, err := d.send("", "Target.disposeBrowserContext", map[string]any{"browserContextId": context}); err != nil {
		t.Fatalf("chrome: %v", err)
	}
	done = true
	return dom
}
