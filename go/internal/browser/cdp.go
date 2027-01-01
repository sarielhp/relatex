package browser

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/overload"
)

// MinimumMajor is the oldest Chromium the checks support. The checks compare what a reader
// notices, not one build's exact boxes, so any later Chrome qualifies; the version each check
// ran on is recorded with its evidence (decision 079).
const MinimumMajor = 154

// ferrumVersion is BrowserCheck::FERRUM, which the Ruby reports name.
const ferrumVersion = "0.18.0"

// timeout is ferrum's timeout and protocol_timeout here (120 s).
const timeout = 120 * time.Second

// viewport is the page size every check lays out in, on a local and a remote browser alike.
var viewport = ojson.Object{{"width", int64(1200)}, {"height", int64(1000)}, {"deviceScaleFactor", int64(1)}, {"mobile", false}}

// chromiumFlags are ferrum 0.18's Chrome defaults (Options::Chrome::DEFAULT_OPTIONS), which
// the Ruby checks launch Chromium with.
var chromiumFlags = []string{"--allow-pre-commit-input", "--disable-background-networking",
	"--disable-background-timer-throttling", "--disable-backgrounding-occluded-windows",
	"--disable-blink-features=AutomationControlled", "--disable-breakpad",
	"--disable-client-side-phishing-detection", "--disable-component-extensions-with-background-pages",
	"--disable-component-update", "--disable-crash-reporter", "--disable-default-apps", "--disable-dev-shm-usage",
	"--disable-extensions",
	"--disable-features=site-per-process,IsolateOrigins,TranslateUI,Translate,MacAppCodeSignClone," +
		"InterestFeedContentSuggestion,OptimizationHints,AcceptCHFrame,MediaRouter",
	"--disable-field-trial-config", "--disable-hang-monitor", "--disable-infobars", "--disable-ipc-flooding-protection",
	"--disable-popup-blocking", "--disable-prompt-on-repost", "--disable-renderer-backgrounding",
	"--disable-search-engine-choice-screen", "--disable-session-crashed-bubble", "--disable-site-isolation-trials",
	"--disable-smooth-scrolling", "--disable-sync", "--disable-translate", "--disable-web-security", "--enable-automation",
	"--enable-features=NetworkService,NetworkServiceInProcess", "--force-color-profile=srgb", "--headless",
	"--hide-scrollbars", "--keep-alive-for-test", "--metrics-recording-only", "--mute-audio", "--no-crash-upload",
	"--no-crashpad", "--no-default-browser-check", "--no-first-run", "--no-startup-window", "--password-store=basic",
	"--remote-allow-origins=*", "--safebrowsing-disable-auto-update", "--use-mock-keychain"}

var (
	listening = regexp.MustCompile(`DevTools listening on (ws://.*[a-zA-Z0-9-]{36})`)
	product   = regexp.MustCompile(`^(?:Headless)?(?:Chrome|Edg)/(\d+)\.\d+\.\d+\.\d+$`)
)

// launchFailure preserves the messages used by receipts and retry classification.
type launchFailure string

func (f launchFailure) Error() string { return string(f) }

const errUnsupported launchFailure = "Browser outside the supported profile"

// errConnectionLost is a connection that ended while commands waited for their answers. Its message
// begins the failure, so a retry (transientFailures) recognizes it whatever command was waiting.
var errConnectionLost = errors.New("browser connection lost")

// event is a CDP event of a session.
type event struct {
	session, method string
	frame           string
	hasFrame        bool
}

// reply is a command's response: its result, or its error.
type reply struct {
	result any
	err    error
}

func cdpFields(response any) func(string) field { return fieldsOf(ojson.Plain(response)) }

// A connection drives one isolated browser page and serves its requests from the export.
type connection struct {
	process  *exec.Cmd
	group    *command.Group
	userData string
	remote   *endpoint
	socket   *socket
	context  string
	session  string
	frame    string
	version  string
	root     string
	// pages are served in place of the files of the same name (ServePage).
	pages map[string][]byte

	mu       sync.Mutex
	nextID   int64
	pending  map[int64]chan reply
	watchers []chan event
	done     chan struct{}
	// expired is the stage deadline's failure once the watchdog closed the connection (stage.go).
	expired error
}

// supported is whether Browser.getVersion's product is a Chrome (or an Edge, decision 129) the checks support.
func supported(name string) bool {
	match := product.FindStringSubmatch(name)
	if match == nil {
		return false
	}
	major, err := strconv.Atoi(match[1])
	return err == nil && major >= MinimumMajor
}

// open connects a browser as the settings say, with a fresh context and page; a failure to
// reach or start it is an error (errUnsupported for a browser outside the profile).
func open(settings Settings) (browser *connection, err error) {
	browser = &connection{pending: map[int64]chan reply{}, done: make(chan struct{})}
	defer func() {
		if value := recover(); value != nil {
			message, ok := failureMessage(value)
			if !ok {
				panic(value)
			}
			err = errors.New(message)
		}
		if err != nil {
			browser.close()
			browser = nil
		}
	}()
	address, err := browser.address(settings)
	if err != nil {
		return browser, err
	}
	return browser, browser.connect(address)
}

// address starts a local Chromium or asks the remote endpoint, and returns the websocket address.
func (b *connection) address(settings Settings) (string, error) {
	if !settings.remote() {
		return b.start()
	}
	remote, err := newEndpoint(settings)
	if err != nil {
		return "", err
	}
	b.remote = remote
	address, err := remote.socketURL()
	if err == nil {
		go remote.keepAlive()
	}
	return address, err
}

func (b *connection) start() (string, error) {
	path := os.Getenv("RELATEX_CHROMIUM")
	if path == "" {
		path = command.ConfiguredTool("browser")
	}
	if path == "" {
		path = DefaultBrowser()
	}
	userData := command.Scratch("ferrum_user_data_dir_")
	b.userData = userData
	arguments := append(append([]string{}, chromiumFlags...), "--remote-debugging-port=0", "--remote-debugging-address=127.0.0.1",
		"--window-size=1200,1000", "--user-data-dir="+userData)
	b.process = overload.Command(path, arguments...)
	// Chromium gets relatex's own environment, as ferrum gives it: the workspace's TMPDIR is too long
	// a path for its singleton socket.
	b.process.Env = os.Environ()
	b.process.SysProcAttr = browserProcAttr()
	return b.spawn()
}

// spawn starts Chromium and reads its DevTools address from its output.
func (b *connection) spawn() (string, error) {
	output, err := b.process.StderrPipe()
	if err != nil {
		return "", err
	}
	b.process.Stdout = nil
	group, err := command.StartGroup(b.process)
	if err != nil {
		return "", err
	}
	b.group = group
	found := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			if match := listening.FindStringSubmatch(scanner.Text()); match != nil {
				found <- match[1]
				break
			}
		}
		for scanner.Scan() {
			continue // Chromium's later output is not read.
		}
	}()
	limited, stop := overload.WithRunningTime(context.Background(), timeout)
	defer stop()
	select {
	case address := <-found:
		return address, nil
	case <-limited.Done():
		return "", launchFailure("Browser process did not produce websocket url within timeout")
	}
}

func (b *connection) connect(address string) error {
	token := ""
	if b.remote != nil {
		token = b.remote.token
	}
	socket, err := dial(address, token)
	if err != nil {
		return fmt.Errorf("browser connection lost: %s: %w", hostOf(address), err)
	}
	b.socket = socket
	go b.read()
	version := cdpFields(b.command("", "Browser.getVersion", nil))
	b.version = toS(version("product").raw)
	if !supported(b.version) {
		return fmt.Errorf("%w: %s", errUnsupported, b.version)
	}
	created := cdpFields(b.command("", "Target.createBrowserContext", ojson.Object{{"disposeOnDetach", true}}))
	b.context = created("browserContextId").stringValue()
	target := cdpFields(b.command("", "Target.createTarget",
		ojson.Object{{"browserContextId", b.context}, {"url", "about:blank"}}))
	attached := cdpFields(b.command("", "Target.attachToTarget",
		ojson.Object{{"targetId", target("targetId").raw}, {"flatten", true}}))
	b.session, b.frame = attached("sessionId").stringValue(), target("targetId").stringValue()
	for _, setup := range []struct {
		method string
		params ojson.Object
	}{{"Fetch.enable", interceptPatterns}, {"Emulation.setDeviceMetricsOverride", viewport}, {"Page.enable", nil},
		{"Page.setLifecycleEventsEnabled", ojson.Object{{"enabled", true}}}, {"Runtime.enable", nil},
		{"DOM.enable", ojson.Object{{"includeWhitespace", "all"}}}, {"CSS.enable", nil}, {"Log.enable", nil}} {
		b.page(setup.method, setup.params)
	}
	return nil
}

func (b *connection) serve(directory string) {
	absolute := checked(filepath.Abs(directory))
	b.mu.Lock()
	b.root = absolute
	b.mu.Unlock()
}

// fulfill answers a paused request from the served directory.
func (b *connection) fulfill(session string, request pausedRequest) {
	b.mu.Lock()
	root, page := b.root, b.pages[pageName(request.address)]
	b.mu.Unlock()
	method, answer := fetchReply(root, request, page)
	b.post(session, method, answer)
}

// read dispatches the browser's messages: replies to their commands, paused requests to fulfill,
// other events to watchers.
func (b *connection) read() {
	defer close(b.done)
	for {
		message, err := b.socket.receive()
		if err != nil {
			// No reply can come any more: the connection is closed, so a write blocked on it returns too.
			b.socket.abort()
			b.failPending(fmt.Errorf("%w: %w", errConnectionLost, err))
			return
		}
		value, err := ojson.Decode(bytes.NewReader(message))
		if err != nil {
			continue
		}
		object, _ := value.(ojson.Object)
		if id, ok := object.Get("id").(int64); ok {
			b.answer(id, object)
			continue
		}
		method, _ := object.Get("method").(string)
		session, _ := object.Get("sessionId").(string)
		params, _ := object.Get("params").(ojson.Object)
		if method == "Fetch.requestPaused" {
			go b.fulfill(session, readPaused(params))
			continue
		}
		frame, hasFrame := params.Get("frameId").(string)
		b.notify(event{session, method, frame, hasFrame})
	}
}

func (b *connection) notify(seen event) {
	b.mu.Lock()
	watchers := append([]chan event{}, b.watchers...)
	b.mu.Unlock()
	for _, watcher := range watchers {
		select {
		case watcher <- seen:
		default:
		}
	}
}

func (b *connection) answer(id int64, object ojson.Object) {
	b.mu.Lock()
	channel := b.pending[id]
	delete(b.pending, id)
	b.mu.Unlock()
	if channel == nil {
		return
	}
	if failure, ok := object.Get("error").(ojson.Object); ok {
		channel <- reply{err: fmt.Errorf("%v", failure.Get("message"))}
		return
	}
	channel <- reply{result: object.Get("result")}
}

func (b *connection) failPending(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, channel := range b.pending {
		channel <- reply{err: err}
		delete(b.pending, id)
	}
}

// send writes a command and returns its id; the reply goes to channel when one is given.
func (b *connection) send(session, method string, params ojson.Object, channel chan reply) (int64, error) {
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	if channel != nil {
		b.pending[id] = channel
	}
	b.mu.Unlock()
	message := map[string]any{"id": id, "method": method, "params": params.Plain()}
	if session != "" {
		message["sessionId"] = session
	}
	payload, err := canonjson.Marshal(message)
	if err != nil {
		return id, err
	}
	return id, b.socket.send(payload)
}

// post sends a command without waiting for its reply (a paused request's answer).
func (b *connection) post(session, method string, params ojson.Object) {
	_, _ = b.send(session, method, params, nil)
}

func (b *connection) command(session, method string, params ojson.Object) any {
	result, err := b.commandWithin(session, method, params, timeout)
	if errors.Is(err, errTimedOut) {
		fail("Timed out waiting for response. It's possible that this happened because something took a very long time" +
			" (for example a page load was slow). If so, setting the :timeout option to a higher value might help.")
	}
	refuse(err)
	return result
}

// errTimedOut is a command that got no answer within its limit.
var errTimedOut = errors.New("timed out")

// commandWithin returns errTimedOut if the command misses its deadline.
func (b *connection) commandWithin(session, method string, params ojson.Object, limit time.Duration) (any, error) {
	channel := make(chan reply, 1)
	id, err := b.send(session, method, params, channel)
	if err != nil {
		b.forget(id)
		return nil, b.lost(fmt.Errorf("%w: %w (during %s)", errConnectionLost, err, method))
	}
	result, err := b.await(id, method, channel, limit)
	return result, b.lost(err)
}

// await waits for the answer of command id on channel, at most limit.
func (b *connection) await(id int64, method string, channel chan reply, limit time.Duration) (any, error) {
	limited, stop := overload.WithRunningTime(context.Background(), limit)
	defer stop()
	select {
	case answer := <-channel:
		return answered(method, answer)
	case <-b.done:
		select {
		case answer := <-channel: // answered just before the connection ended
			return answered(method, answer)
		default:
		}
		// The connection ended before this command was sent or answered: no answer will come.
		b.forget(id)
		return nil, fmt.Errorf("%w (during %s)", errConnectionLost, method)
	case <-limited.Done():
		b.forget(id)
		return nil, errTimedOut
	}
}

// answered is a command's answer as commandWithin returns it. A lost connection keeps its reason
// first and names the command after it: books/0003 (2026-11-08) failed its export on "Runtime.evaluate:
// browser connection lost: EOF", which the retry did not recognize as the method came first.
func answered(method string, answer reply) (any, error) {
	if errors.Is(answer.err, errConnectionLost) {
		return nil, fmt.Errorf("%w (during %s)", answer.err, method)
	}
	if answer.err != nil {
		return nil, fmt.Errorf("%s: %w", method, answer.err)
	}
	return answer.result, nil
}

// lost is err, or the stage's timeout when the watchdog ended the connection: a command it cut short
// failed because the stage ran out of time, not because the browser went away.
func (b *connection) lost(err error) error {
	if err == nil {
		return nil
	}
	if expired := b.stageExpired(); expired != nil {
		return expired
	}
	return err
}

// expire ends the connection at the stage's deadline: every command waiting on it fails with err.
func (b *connection) expire(err error) {
	b.mu.Lock()
	b.expired = err
	b.mu.Unlock()
	if b.socket != nil {
		b.socket.abort()
	}
}

func (b *connection) stageExpired() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.expired
}

func (b *connection) forget(id int64) {
	b.mu.Lock()
	delete(b.pending, id)
	b.mu.Unlock()
}

// Page sends a command to the page's session.
func (b *connection) page(method string, params ojson.Object) any {
	return b.command(b.session, method, params)
}

// watch subscribes to the browser's events until the returned stop is called.
func (b *connection) watch() (chan event, func()) {
	channel := make(chan event, 4096)
	b.mu.Lock()
	b.watchers = append(b.watchers, channel)
	b.mu.Unlock()
	return channel, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		for index, watcher := range b.watchers {
			if watcher == channel {
				b.watchers = append(b.watchers[:index], b.watchers[index+1:]...)
				return
			}
		}
	}
}

// goTo waits for the navigated main frame to stop loading.
func (b *connection) goTo(address string) {
	events, stop := b.watch()
	defer stop()
	response := cdpFields(b.page("Page.navigate", ojson.Object{{"url", address}}))
	if text, ok := response("errorText").raw.(string); ok && text != "" && text != "net::ERR_ABORTED" {
		fail("Request to %s failed (%s)", address, text)
	}
	frame, _ := response("frameId").raw.(string)
	if frame == "" {
		frame = b.frame
	}
	limited, cancel := overload.WithRunningTime(context.Background(), timeout)
	defer cancel()
	for {
		select {
		case seen := <-events:
			if seen.session == b.session && seen.method == "Page.frameStoppedLoading" && seen.hasFrame && seen.frame == frame {
				return
			}
		case <-b.done:
			fail("%v", b.lost(fmt.Errorf("%w while loading %s", errConnectionLost, address)))
		case <-limited.Done():
			fail("Timed out waiting for response")
		}
	}
}

func (b *connection) evaluate(expression string) any {
	response := b.page("Runtime.evaluate", ojson.Object{{"expression", "(function() { return " + expression + " })()"}, {"returnByValue", true}})
	return checked(evaluatedValue(response))
}

func evaluatedValue(response any) (any, error) {
	object, _ := response.(ojson.Object)
	if details := object.Get("exceptionDetails"); details != nil {
		return nil, fmt.Errorf("JavaScript error: %v", inspectValue(ojson.Plain(details)))
	}
	result, _ := object.Get("result").(ojson.Object)
	return result.Get("value"), nil
}

// close disposes the remote context or cleans up the local process and profile.
func (b *connection) close() {
	if b.remote != nil && b.context != "" && b.socket != nil {
		b.disposeContext()
	}
	if b.socket != nil {
		b.socket.close()
	}
	b.remote.close()
	if b.group != nil {
		b.group.Kill()
		b.group.Close()
		_ = b.process.Wait()
	}
	if b.userData != "" {
		_ = os.RemoveAll(filepath.Clean(b.userData))
	}
}

// disposeContext closes the page's context on a shared browser, waiting a little for the answer.
func (b *connection) disposeContext() {
	channel := make(chan reply, 1)
	if _, err := b.send("", "Target.disposeBrowserContext", ojson.Object{{"browserContextId", b.context}}, channel); err != nil {
		return
	}
	select {
	case <-channel:
	case <-b.done:
	case <-time.After(5 * time.Second):
	}
}
