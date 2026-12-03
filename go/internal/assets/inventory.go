package assets

import (
	"runtime"
	"slices"
	"sync"

	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/omap"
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
		return mediamodel.PNGFromBytes(data, uses[0].raw).Descriptor(), nil
	}
	builder := NewDerivatives(data, uses[0].raw)
	var asset map[string]any
	for _, image := range uses {
		asset = builder.Add(image.fetchPlacement())
	}
	return asset, nil
}

func allSimplePNG(uses []readingImage) bool {
	for _, image := range uses {
		if !image.isSimplePNG() {
			return false
		}
	}
	return true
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
