package fixture

type linkAlias = writer

var linkTag = sharedTag

func linkHelper() {}

func (e *exporter) link() {
	_ = solo(e)
	w := &writer{}
	w.write()
	_ = sharedTag
	_ = sharedLimit
}
