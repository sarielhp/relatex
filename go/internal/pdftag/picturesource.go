package pdftag

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Which picture an object of the PDF is. LuaTeX writes no file name for an included picture, but it copies
// it: a source PDF page's content becomes the form's, a JPEG file the image's data, a PNG's samples the
// image's. An image of the model and an object it could be are compared by a key made of that content, so
// that pictures of one size never take each other's place. The key is first an outline (a page's content
// stream with the sizes of the images it draws, a raster's kind and size in pixels), which costs no image
// data; sources whose outlines are equal are told apart by a digest of the image data as well.

// pictureSource is what an image of the model shows: a file of the document's media and a page of it.
type pictureSource struct {
	asset string // the original's SHA-256
	page  int    // from 1; 1 for a raster
}

// mediaAsset is one picture file the document holds.
type mediaAsset struct {
	Metadata struct {
		Width  float64 `json:"pixel_width"`
		Height float64 `json:"pixel_height"`
	} `json:"metadata"`
	Representations struct {
		Original struct {
			MIME string `json:"mime_type"`
			Data string `json:"data_uri"`
		} `json:"original"`
	} `json:"representations"`
}

// data is the original file's bytes, nil when the document does not hold them.
func (a mediaAsset) data() []byte {
	_, encoded, _ := strings.Cut(a.Representations.Original.Data, ",")
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	return data
}

// sourceOf is what an image of the model shows, its zero value when the document does not say.
func sourceOf(image contentItem) pictureSource {
	if image.Asset == "" {
		return pictureSource{}
	}
	source := pictureSource{asset: image.Asset, page: 1}
	if image.Placement != nil && image.Placement.Page > 1 {
		source.page = image.Placement.Page
	}
	return source
}

// pictureKeys are the keys of the sources of the document's images and of the objects of its PDF.
type pictureKeys struct {
	file    *pdfFile
	assets  map[string]mediaAsset
	pages   map[pictureSource]sourcePage
	digests imageDigests
	sources map[pictureSource]string // "" for a source that could not be read
	known   map[string]bool          // the keys of the sources
	crowded map[string]bool          // the outlines of the sources, true for one that several share
}

// identifyPictures gives every image of the model and every object of the pages the key of its picture.
func (t *tagger) identifyPictures() {
	keys := newPictureKeys(t.file, t.doc.Assets.Items, slices.Collect(maps.Values(t.builder.pictures)), t.options.Target)
	t.doc.Assets.Items = nil // the files are large and not read again
	t.pictureKey = map[string]string{}
	for leaf, source := range t.builder.pictures {
		t.pictureKey[leaf] = keys.sources[source]
	}
	for i := range t.binding.images {
		t.binding.images[i].key = t.pictureKey[t.binding.images[i].leaf]
	}
	objects := keys.objects(t.prepared)
	for _, page := range t.prepared {
		for i := range page.items {
			if imageObject(page.items[i]) {
				page.items[i].key = objects[page.items[i].ref]
			}
		}
	}
}

// newPictureKeys reads the sources, through scratch files beside target.
func newPictureKeys(file *pdfFile, assets map[string]mediaAsset, wanted []pictureSource, target string) *pictureKeys {
	k := &pictureKeys{file: file, assets: assets, digests: imageDigests{}, sources: map[pictureSource]string{},
		known: map[string]bool{}, crowded: map[string]bool{}}
	scratch, err := os.MkdirTemp(filepath.Dir(target), "sources-")
	if err != nil {
		return k
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	slices.SortFunc(wanted, comparePictureSources)
	wanted = slices.Compact(wanted)
	k.pages = readSourcePages(file.qpdf, scratch, assets, wanted)
	for _, source := range wanted {
		outline := k.sourceOutline(source)
		k.sources[source] = outline
		if outline != "" {
			_, shared := k.crowded[outline]
			k.crowded[outline] = shared
		}
	}
	k.digestSources(wanted)
	for _, source := range wanted {
		if outline := k.sources[source]; k.crowded[outline] {
			k.sources[source] = joinKey(outline, k.sourceContent(source))
		}
		if key := k.sources[source]; key != "" {
			k.known[key] = true
		}
	}
	return k
}

func comparePictureSources(a, b pictureSource) int {
	if a.asset != b.asset {
		return strings.Compare(a.asset, b.asset)
	}
	return a.page - b.page
}

// joinKey adds the digest of the image data to an outline: no key when the data could not be read.
func joinKey(outline, content string) string {
	if content == "" {
		return ""
	}
	return outline + "+" + content
}

// sourceOutline is the outline of a source.
func (k *pictureKeys) sourceOutline(source pictureSource) string {
	asset := k.assets[source.asset]
	switch asset.Representations.Original.MIME {
	case "application/pdf":
		if read, ok := k.pages[source]; ok {
			return read.file.pageOutline(read.page)
		}
	case "image/jpeg":
		return rasterOutline("jpeg", asset.Metadata.Width, asset.Metadata.Height)
	case "image/png":
		return rasterOutline("raster", asset.Metadata.Width, asset.Metadata.Height)
	}
	return ""
}

func rasterOutline(kind string, width, height float64) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	return fmt.Sprintf("%s %gx%g", kind, width, height)
}

// digestSources reads the images the pages of the crowded sources draw.
func (k *pictureKeys) digestSources(wanted []pictureSource) {
	refs := map[*pdfFile][]string{}
	for _, source := range wanted {
		if read, ok := k.pages[source]; ok && k.crowded[k.sources[source]] {
			refs[read.file] = append(refs[read.file], read.file.drawnImages(read.page.resources)...)
		}
	}
	for file, images := range refs {
		k.digests.read(file, images)
	}
}

// sourceContent is the digest of a source's image data.
func (k *pictureKeys) sourceContent(source pictureSource) string {
	asset := k.assets[source.asset]
	switch asset.Representations.Original.MIME {
	case "application/pdf":
		read := k.pages[source]
		return k.digests.all(read.file, read.file.drawnImages(read.page.resources))
	case "image/jpeg":
		return onlyImage(source.asset) // LuaTeX copies the file
	case "image/png":
		return onlyImage(pngPixels(asset.data()))
	}
	return ""
}

// objects are the keys of the images and forms the pages paint, by reference; an object that is none of the
// document's sources has none.
func (k *pictureKeys) objects(pages []*prepared) map[string]string {
	shown := map[string]shownObject{}
	var images []string
	for _, page := range pages {
		for _, entry := range page.items {
			if _, seen := shown[entry.ref]; seen || entry.ref == "" || !imageObject(entry) {
				continue
			}
			object := k.shown(entry.ref, 0)
			shown[entry.ref] = object
			if k.crowded[object.outline] {
				images = append(images, k.objectImages(object.ref)...)
			}
		}
	}
	k.digests.read(k.file, images)
	keys := map[string]string{}
	for ref, object := range shown {
		key := object.outline
		if k.crowded[key] {
			key = joinKey(key, k.digests.all(k.file, k.objectImages(object.ref)))
		}
		if k.known[key] {
			keys[ref] = key
		}
	}
	return keys
}

// shownObject is the object that shows a source, with its outline.
type shownObject struct{ ref, outline string }

// shown is the object itself when it has the outline of a source, else the one that it is only a box around
// (an author's photograph saved in a box); its zero value when it shows no source.
func (k *pictureKeys) shown(ref string, depth int) shownObject {
	outline := k.file.objectOutline(ref)
	if _, source := k.crowded[outline]; source {
		return shownObject{ref, outline}
	}
	if inner := k.file.boxed(ref); inner != "" && depth < 4 {
		return k.shown(inner, depth+1)
	}
	return shownObject{}
}

// boxed is the one object a form draws when it draws nothing else, "" otherwise.
func (f *pdfFile) boxed(ref string) string {
	dict := f.refDict(ref)
	if dict.text("/Subtype") != "/Form" {
		return ""
	}
	content, err := f.streamData(ref)
	if err != nil {
		return ""
	}
	operations, err := parseContent(content)
	if err != nil {
		return ""
	}
	inner := ""
	for _, op := range operations {
		switch op.operator {
		case "q", "Q", "cm", "gs", "re", "W", "W*", "n", "g", "G", "rg", "RG", "k", "K", "w", "J", "j", "M", "d":
		case "Do":
			if inner != "" || len(op.operands) == 0 {
				return ""
			}
			inner = f.dict(f.dict(dict["/Resources"])["/XObject"]).text(string(op.operands[0].raw))
		default:
			return ""
		}
	}
	return inner
}

// objectImages are the images whose data tells an object from others of its outline.
func (k *pictureKeys) objectImages(ref string) []string {
	dict := k.file.refDict(ref)
	if dict.text("/Subtype") == "/Image" {
		return []string{ref}
	}
	return k.file.drawnImages(k.file.dict(dict["/Resources"]))
}

// objectOutline is the outline of an object.
func (f *pdfFile) objectOutline(ref string) string {
	dict := f.refDict(ref)
	if dict.text("/Subtype") == "/Image" {
		kind := "raster"
		if f.copiedJPEG(dict) {
			kind = "jpeg"
		}
		return rasterOutline(kind, numberOf(f.resolve(dict["/Width"])), numberOf(f.resolve(dict["/Height"])))
	}
	content, err := f.streamData(ref)
	if err != nil {
		return ""
	}
	return f.formOutline(content, f.dict(dict["/Resources"]))
}

// copiedJPEG reports whether an image's data is a JPEG file.
func (f *pdfFile) copiedJPEG(dict pdfDict) bool {
	filter := f.resolve(dict["/Filter"])
	if list, ok := filter.(pdfArray); ok && len(list) > 0 {
		filter = f.resolve(list[len(list)-1])
	}
	return textOf(filter) == "/DCTDecode"
}

// pageOutline is a source page's outline, that of the form LuaTeX makes of it.
func (f *pdfFile) pageOutline(p page) string {
	content, err := f.contentData(p)
	if err != nil {
		return ""
	}
	return f.formOutline(content, p.resources)
}

// formOutline is a digest of a content stream, of the streams of the forms it can draw and of the sizes of
// the images it can. White space is left out: where a page has several streams it differs between the two.
func (f *pdfFile) formOutline(content []byte, resources pdfDict) string {
	hash := sha256.New()
	add := func(data []byte) {
		sum := sha256.Sum256(withoutSpace(data))
		hash.Write(sum[:])
	}
	add(content)
	f.drawn(resources, func(name, ref string, dict pdfDict) {
		if dict.text("/Subtype") == "/Image" {
			add([]byte(name + " " + rasterOutline("", numberOf(f.resolve(dict["/Width"])), numberOf(f.resolve(dict["/Height"])))))
			return
		}
		data, _ := f.streamData(ref)
		add(append([]byte(name+" "), data...))
	})
	return "form " + hex.EncodeToString(hash.Sum(nil))
}

func withoutSpace(data []byte) []byte {
	return slices.DeleteFunc(slices.Clone(data), func(b byte) bool {
		return b == 0 || b == '\t' || b == '\n' || b == '\f' || b == '\r' || b == ' '
	})
}

// drawn visits the images and forms in resources, and in the resources of those forms, by name.
func (f *pdfFile) drawn(resources pdfDict, visit func(name, ref string, dict pdfDict)) {
	seen := map[string]bool{}
	var walk func(pdfDict)
	walk = func(resources pdfDict) {
		xobjects := f.dict(resources["/XObject"])
		for _, name := range slices.Sorted(maps.Keys(xobjects)) {
			ref := xobjects.text(name)
			dict := f.refDict(ref)
			if dict == nil || seen[ref] {
				continue
			}
			seen[ref] = true
			visit(name, ref, dict)
			walk(f.dict(dict["/Resources"]))
		}
	}
	walk(resources)
}

// drawnImages are the images in resources, and in the resources of the forms there, in the order of drawn.
func (f *pdfFile) drawnImages(resources pdfDict) []string {
	var images []string
	f.drawn(resources, func(_, ref string, dict pdfDict) {
		if dict.text("/Subtype") == "/Image" {
			images = append(images, ref)
		}
	})
	return images
}
