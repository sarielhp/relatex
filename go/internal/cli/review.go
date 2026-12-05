package cli

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/reviewpage"
)

// reviewRequest is what a relatex review command line asked for.
type reviewRequest struct {
	output, scope string
	port          int64
	options       reviewpage.Options
	seeded        bool
}

// reviewLong is the review command's help (decision 202).
const reviewLong = "Serves a page on 127.0.0.1 for the AI review round's verdicts (relatex/judge.toml) on each paper's\n" +
	"figure-description drafts and colour captions: escalations first, then revisions, then a random sample of\n" +
	"what the judges accepted. Answers are written at once (accept: relatex alt accept, or the caption's attestation\n" +
	"in relatex/hints.json; edit: your own text; reject: left open and recorded in judge.toml). After a clean sample,\n" +
	"one bulk accept closes the rest as reviewed by AI, sampled by you (provenance sampled), never as your own review.\n" +
	"Stop the server with Ctrl-C."

func reviewSpec(root string) commandSpec {
	request := reviewRequest{scope: "review", options: reviewpage.Options{Rate: 0.05, Minimum: 10, MaxFailures: 2}}
	options := []clihelp.Option{
		textFlag("-o, --output <dir>", "The export directory of a single paper (default DIR/output when it holds an export, else the project cache's)", &request.output),
		integerFlag("--port <n>", "The port on 127.0.0.1 (default 0: a free one)", func(value int64) { request.port = value }),
		numberFlag("--sample-rate <f>", "The share of the judge-accepted items sampled (default 0.05)", func(value float64) { request.options.Rate = value }),
		integerFlag("--sample-min <n>", "The least sample size per kind (default 10)", func(value int64) { request.options.Minimum = int(value) }),
		integerFlag("--seed <n>", "The sample's random seed (default random; give it again to resume a sample)", func(value int64) {
			request.options.Seed, request.seeded = uint64(value), true
		}),
		textFlag("--scope <name>", "Names the sample in what a bulk accept writes (default review)", &request.scope),
	}
	return commandSpec{name: "review", description: "Answer the AI review round's verdicts on figure descriptions and colour captions",
		long: reviewLong, usage: Name + " review DIRECTORY... [options]", options: options, args: clihelp.MinimumNArgs(1),
		run: func(rest []string) ojson.Object { return review(root, rest, request) }}
}

func review(root string, directories []string, request reviewRequest) ojson.Object {
	if request.output != "" && len(directories) > 1 {
		fail("--output names the export of a single paper")
	}
	if request.options.Rate <= 0 || request.options.Rate > 1 || request.options.Minimum < 1 {
		fail("--sample-rate is in (0, 1] and --sample-min at least 1")
	}
	if !request.seeded {
		request.options.Seed = randomSeed()
	}
	request.options.Scope, request.options.Today = request.scope, today()
	papers := make([]reviewpage.Paper, 0, len(directories))
	for _, directory := range directories {
		papers = append(papers, reviewPaper(root, directory, request.output))
	}
	session, err := reviewpage.Open(papers, request.options)
	if err != nil {
		failRuntime("%v", err)
	}
	serveReview(session, int(request.port), request.options.Seed)
	return ojson.Object{{"status", "success"}}
}

// reviewPaper is a paper directory and its last export: the given output, else DIR/output when it
// holds an export, else the project cache's product.
func reviewPaper(root, directory, output string) reviewpage.Paper {
	directory, _ = paperArg(directory)
	directory = expandPath(directory)
	if output == "" {
		output = filepath.Join(directory, "output")
		if _, err := os.Stat(filepath.Join(output, "document.json.gz")); err != nil {
			settings, _ := loadConfig(directory)
			output = lastProduct(directory, settings)
		}
	}
	output = expandPath(output)
	paper := reviewpage.Paper{Root: root, Name: filepath.Base(directory), Dir: directory, Output: output}
	if _, err := os.Stat(filepath.Join(output, "document.json.gz")); err == nil {
		paper.Doc = requireMap(readBundle(root, filepath.Join(output, "document.json.gz"))["document"])
	}
	if _, err := os.Stat(filepath.Join(output, "accessibility.json")); err == nil {
		paper.Report = readJSON(filepath.Join(output, "accessibility.json"))
	}
	return paper
}

// serveReview listens on 127.0.0.1, says where, and serves until the process is stopped.
func serveReview(session *reviewpage.Session, port int, seed uint64) {
	listener, err := reviewpage.Listen(port)
	if err != nil {
		failRuntime("cannot listen on 127.0.0.1:%d: %v", port, err)
	}
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		failRuntime("review server: the listener has no TCP address")
	}
	number := address.Port
	server, err := reviewpage.NewServer(session, number)
	if err != nil {
		failRuntime("%v", err)
	}
	warn(messages, fmt.Sprintf("review page: http://127.0.0.1:%d/ (seed %d; Ctrl-C stops it)", number, seed))
	httpServer := &http.Server{Handler: server.Handler(), ReadHeaderTimeout: 10 * time.Second}
	if err := httpServer.Serve(listener); err != nil {
		failRuntime("review server: %v", err)
	}
}

func randomSeed() uint64 {
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return uint64(time.Now().UnixNano())
	}
	return binary.BigEndian.Uint64(bytes[:]) >> 1
}
