package fixture

type note struct{ write int }

func (e *exporter) consume() {
	n := note{}
	_ = n.write
	_ = e.shared
	_ = e.tags
}
