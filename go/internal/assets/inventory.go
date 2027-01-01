package assets

import (
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// ReadInventory verifies the reading's images against their artifact bytes.
func ReadInventory(reading map[string]any, read func(string) ([]byte, error)) (_ *mediamodel.Inventory, err error) {
	defer stagefail.Recover(&err)
	images := decodeReadingImages(reading)
	placed := slices.ContainsFunc(images, func(image readingImage) bool { return image.hasPlacement })
	if !placed {
		return pngFromReading(images, read)
	}
	groups := omap.New[string, []readingImage]()
	for _, image := range images {
		sha := image.fetchSHA()
		uses, _ := groups.Get(sha)
		groups.Set(sha, append(uses, image))
	}
	type group struct {
		sha  string
		uses []readingImage
	}
	ordered := []group{}
	groups.Each(func(sha string, uses []readingImage) { ordered = append(ordered, group{sha, uses}) })
	// Each source is turned into its representations by programs of its own: the groups run side by
	// side, and the first failure in order is the one raised.
	descriptors := make([]map[string]any, len(ordered))
	failures := make([]error, len(ordered))
	unexpected := make([]any, len(ordered))
	limit := make(chan struct{}, runtime.NumCPU())
	var wait sync.WaitGroup
	for index, item := range ordered {
		wait.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			defer func() { unexpected[index] = recover() }()
			descriptors[index], failures[index] = describeUses(item.uses, read)
		})
	}
	wait.Wait()
	for i, failure := range failures {
		if unexpected[i] != nil {
			panic(unexpected[i])
		}
		if failure != nil {
			return nil, failure
		}
	}
	items := make(map[string]map[string]any, len(ordered))
	for index, item := range ordered {
		items[item.sha] = descriptors[index]
	}
	return &mediamodel.Inventory{Status: "source_verified", Items: items}, nil
}

// describeUses is the asset of one source: its descriptor with every placement of its uses.
func describeUses(uses []readingImage, read func(string) ([]byte, error)) (_ map[string]any, err error) {
	defer stagefail.Recover(&err)
	for _, image := range uses {
		if !image.hasPlacement {
			return nil, stagefail.Failure{Message: "Mixed legacy and placement-aware media in one producer"}
		}
	}
	data, err := readSources(uses, read)
	if err != nil {
		return nil, err
	}
	if allSimplePNG(uses) {
		png := mediamodel.PNGFromBytes(data, uses[0].raw)
		if !slices.ContainsFunc(uses, func(image readingImage) bool { return image.stretched(png) }) {
			return png.Descriptor(), nil
		}
	}
	builder := NewDerivatives(data, uses[0].raw)
	for _, image := range uses {
		builder.place(image.fetchPlacement())
	}
	return builder.asset.record(), nil
}

func allSimplePNG(uses []readingImage) bool {
	for _, image := range uses {
		if !image.isSimplePNG() {
			return false
		}
	}
	return true
}

// sameShape is how far the printed proportions may differ from those of the pixels, in parts of one: sizes are written with a few digits.
const sameShape = 0.02

// stretched tells whether TeX printed the bitmap in other proportions than its pixels have (\pgfimage[width=4cm,height=1cm]). Shown as it is, a
// browser that sets the height of a picture for a narrow screen, and a Markdown reader, would give it those of the pixels: it needs the
// drawing around it that a placed picture has.
func (img readingImage) stretched(png *mediamodel.PNG) bool {
	width, height := rubynum.Float(mustField(img.fetchPlacement(), "width_sp")), rubynum.Float(mustField(img.fetchPlacement(), "height_sp"))
	across, down := float64(width*float64(png.Info.PixelHeight)), float64(height*float64(png.Info.PixelWidth))
	return math.Abs(across-down) > sameShape*down
}

func readSources(uses []readingImage, read func(string) ([]byte, error)) ([]byte, error) {
	files := map[string][]byte{}
	for _, image := range uses {
		path := image.fetchFilename()
		if _, ok := files[path]; ok {
			continue
		}
		data, err := read(path)
		if err != nil {
			return nil, err
		}
		files[path] = data
	}
	for _, image := range uses {
		data := files[image.fetchFilename()]
		if !image.matchesBytes(data) {
			fail("Repeated media source declaration differs from original bytes")
		}
		if !image.sameMime(uses[0]) {
			fail("Repeated media MIME declarations differ")
		}
	}
	return files[uses[0].fetchFilename()], nil
}

// pngFromReading is PaperPNGAssets.from_reading: each observed file resolved through
// immutable probe evidence.
func pngFromReading(images []readingImage, read func(string) ([]byte, error)) (*mediamodel.Inventory, error) {
	if len(images) == 0 {
		return &mediamodel.Inventory{Status: "unverified"}, nil
	}
	files := map[string]*mediamodel.PNG{}
	items := map[string]map[string]any{}
	for _, image := range images {
		path := image.fetchFilename()
		png, ok := files[path]
		if !ok {
			data, err := read(path)
			if err != nil {
				return nil, err
			}
			png = mediamodel.NewPNG(data, image.raw)
			files[path] = png
		}
		if !image.matchesPNGMetadata(png) {
			fail("Conflicting PNG source declarations")
		}
		sha := image.fetchSHA()
		if _, seen := items[sha]; !seen {
			items[sha] = png.Descriptor()
		}
	}
	return &mediamodel.Inventory{Status: "source_verified", Items: items}, nil
}
