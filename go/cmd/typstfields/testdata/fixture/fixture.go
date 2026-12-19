package fixture

type exporter struct {
	count  int
	other  int
	shared int
	tags   map[string]int
	list   []string
}

func (e *exporter) helper() int { return e.count }

func (e *exporter) run() int {
	e.count++
	e.list = append(e.list, "x")
	e.tags["k"] = 1
	p := &e.other
	_ = p
	e.shared = e.helper()
	return e.count
}

func (e *exporter) also() { e.shared = 2 }

func top(e *exporter, other *exporter) {
	e.list[0] = "y"
	e.consume()
	other.helper()
}

type writer struct{}

func (w *writer) write() {}

func solo(e *exporter) { _ = e.shared }

const sharedLimit = 3

var sharedTag = "t"

func uncalled() { linkHelper() }
