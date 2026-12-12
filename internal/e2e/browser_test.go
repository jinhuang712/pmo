package e2e

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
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
// window. The pages are files, so a name that does not resolve costs them nothing.
var chromeFlags = []string{
	"--headless", "--disable-gpu", "--remote-debugging-pipe", "--no-first-run", "--no-default-browser-check",
	"--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-extensions",
	"--disable-default-apps", "--disable-breakpad", "--disk-cache-size=1", "--media-cache-size=1", "--mute-audio", "--host-resolver-rules=MAP * ~NOTFOUND",
}

// devtools talks the DevTools protocol with a browser over a pipe: one JSON message at a time, each ended by a NUL.
type devtools struct {
	out  *os.File
	in   *os.File
	read *bufio.Reader
	next int
	// wait is how long a call may wait for its answer.
	wait time.Duration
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
func startBrowser(t *testing.T) *devtools {
	t.Helper()
	toBrowser, fromHere, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	fromBrowser, toHere, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := os.MkdirTemp("", "pmo-chrome-")
	if err != nil {
		t.Fatal(err)
	}
	args := append([]string{"--user-data-dir=" + profile}, chromeFlags...)
	cmd := start("", "", chrome(t), args...)
	cmd.ExtraFiles = []*os.File{toBrowser, toHere} // the browser reads file 3 and writes file 4
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("chrome: %v", err)
	}
	_ = toBrowser.Close()
	_ = toHere.Close()
	d := &devtools{out: fromHere, in: fromBrowser, read: bufio.NewReader(fromBrowser), wait: pageDeadline + 30*time.Second}
	t.Cleanup(func() { d.end(cmd, profile) })
	return d
}

// end closes the browser. It is asked to close, so that its helpers stop writing to the profile; it is ended with its
// whole group when it does not close in time, since its teardown can run out under load, and a check has nothing to
// learn from that. The profile is a temp folder that is removed as well as it can be.
func (d *devtools) end(cmd *exec.Cmd, profile string) {
	d.wait = 5 * time.Second
	_, _ = d.send("", "Browser.close", nil)
	stopped := make(chan struct{})
	go func() { _ = cmd.Wait(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-stopped
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // helpers that are left
	_ = d.out.Close()
	_ = d.in.Close()
	_ = os.RemoveAll(profile)
}

// open makes a tab of the given size at the page and returns the session that talks to it.
func (d *devtools) open(page, size string) (string, error) {
	var w, h int
	if _, err := fmt.Sscanf(size, "%d,%d", &w, &h); err != nil {
		return "", fmt.Errorf("size %q: %w", size, err)
	}
	raw, err := d.send("", "Target.createTarget", map[string]any{"url": "about:blank"})
	if err != nil {
		return "", err
	}
	var target struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(raw, &target); err != nil {
		return "", err
	}
	raw, err = d.send("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true})
	if err != nil {
		return "", err
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(raw, &attached); err != nil {
		return "", err
	}
	if _, err := d.send(attached.SessionID, "Emulation.setDeviceMetricsOverride", map[string]any{"width": w, "height": h, "deviceScaleFactor": 1, "mobile": false}); err != nil {
		return "", err
	}
	_, err = d.send(attached.SessionID, "Page.navigate", map[string]any{"url": page})
	return attached.SessionID, err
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

// renderPage opens the page in a headless browser of the given size, which shows no window, waits for the signal of
// the page, and returns the page as it stands then. ready is an expression that holds when the page is done.
func renderPage(t *testing.T, page, hash, size, ready string) string {
	t.Helper()
	chromeSlots <- struct{}{}
	defer func() { <-chromeSlots }()
	d := startBrowser(t)
	session, err := d.open("file://"+page+"#"+hash, size)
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
	return dom
}
