package pdftag

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The source files and the image data the keys of pictures (picturesource.go) are made from.

// sourcePage is a page of a source PDF, in the file it was read from.
type sourcePage struct {
	file *pdfFile
	page page
}

// readSourcePages reads the pages the images of the model show of their source PDFs, through files in
// scratch. A page that cannot be read is left out.
func readSourcePages(qpdf, scratch string, assets map[string]mediaAsset, wanted []pictureSource) map[pictureSource]sourcePage {
	var held []pictureSource
	for _, source := range wanted {
		asset := assets[source.asset]
		if asset.Representations.Original.MIME != "application/pdf" {
			continue
		}
		data := asset.data()
		if data != nil && os.WriteFile(filepath.Join(scratch, source.asset+".pdf"), data, 0o600) == nil {
			held = append(held, source)
		}
	}
	pages := map[pictureSource]sourcePage{}
	collectSourcePages(qpdf, scratch, held, pages)
	return pages
}

// collectSourcePages reads the pages from one PDF made of them all: runs of qpdf for each of a book's 800
// figures would take longer than the tagging. When qpdf refuses it, the halves are read apart.
func collectSourcePages(qpdf, scratch string, wanted []pictureSource, pages map[pictureSource]sourcePage) {
	if len(wanted) == 0 {
		return
	}
	if file, read := mergedPages(qpdf, scratch, wanted); len(read) == len(wanted) {
		for i, source := range wanted {
			pages[source] = sourcePage{file: file, page: read[i]}
		}
		return
	}
	if half := len(wanted) / 2; half > 0 {
		collectSourcePages(qpdf, scratch, wanted[:half], pages)
		collectSourcePages(qpdf, scratch, wanted[half:], pages)
	}
}

// mergedPages are the pages in the order wanted, from one PDF in scratch; nil when they cannot be read.
func mergedPages(qpdf, scratch string, wanted []pictureSource) (*pdfFile, []page) {
	first := wanted[0]
	merged := filepath.Join(scratch, strings.Join([]string{"pages", first.asset, strconv.Itoa(first.page), strconv.Itoa(len(wanted))}, "-")+".pdf")
	arguments := []string{"--empty", "--object-streams=disable", "--remove-unreferenced-resources=no", "--pages"}
	for _, source := range wanted {
		arguments = append(arguments, filepath.Join(scratch, source.asset+".pdf"), strconv.Itoa(source.page))
	}
	if _, err := runQPDF(qpdf, append(arguments, "--", merged)...); err != nil {
		return nil, nil
	}
	file, err := readPDF(qpdf, merged)
	if err != nil {
		return nil, nil
	}
	return file, file.pages()
}

const (
	// imageBatch is the image data, in bytes, that one run of qpdf reads.
	imageBatch = 64 << 20
	// mostPixels is the largest image whose data is read.
	mostPixels = 100 << 20
)

// imageRef is an image of a PDF.
type imageRef struct {
	file *pdfFile
	ref  string
}

// imageDigests are the digests of the images read, "" for one that could not be.
type imageDigests map[imageRef]string

// all are the digests of several images as one text, "" when one is not known.
func (d imageDigests) all(file *pdfFile, refs []string) string {
	digests := []string{strconv.Itoa(len(refs))}
	for _, ref := range refs {
		digest := d[imageRef{file, ref}]
		if digest == "" {
			return ""
		}
		digests = append(digests, digest)
	}
	return strings.Join(digests, " ")
}

// onlyImage is what all gives for one image.
func onlyImage(digest string) string {
	if digest == "" {
		return ""
	}
	return "1 " + digest
}

// read adds the digests of a file's images, a batch at a time: a document can hold gigabytes of image data.
func (d imageDigests) read(file *pdfFile, refs []string) {
	var batch []string
	size := 0
	flush := func() {
		d.readBatch(file, batch)
		batch, size = nil, 0
	}
	for _, ref := range refs {
		if _, seen := d[imageRef{file, ref}]; seen {
			continue
		}
		d[imageRef{file, ref}] = ""
		raster := file.rasterOf(ref)
		if raster.width*raster.height > mostPixels {
			continue
		}
		if size += raster.width * raster.height * max(raster.components, 1); size > imageBatch {
			flush()
		}
		batch = append(batch, ref)
	}
	flush()
}

func (d imageDigests) readBatch(file *pdfFile, refs []string) {
	if len(refs) == 0 {
		return
	}
	keys := make([]string, len(refs))
	for i, ref := range refs {
		keys[i] = objectKey(ref)
	}
	objects, err := jsonObjects(file.qpdf, file.path, true, keys...)
	if err != nil {
		return
	}
	for _, ref := range refs {
		stream := objects[objectKey(ref)].stream
		if stream == nil {
			continue
		}
		if data, err := base64.StdEncoding.DecodeString(stream.encodedData()); err == nil {
			d[imageRef{file, ref}] = file.rasterOf(ref).digest(data)
		}
	}
}

// raster is how an image's data holds its pixels.
type raster struct {
	width, height int
	components    int    // of a pixel: 1 or 3; 0 when its colours are not read
	bits          int    // of a component
	palette       []byte // RGB or grey entries, for an indexed image
	entry         int    // the components of a palette entry
}

// rasterOf reads an image's dictionary. A copied JPEG has no components: its data is a file.
func (f *pdfFile) rasterOf(ref string) raster {
	dict := f.refDict(ref)
	r := raster{width: int(numberOf(f.resolve(dict["/Width"]))), height: int(numberOf(f.resolve(dict["/Height"]))),
		bits: int(numberOf(f.resolve(dict["/BitsPerComponent"])))}
	if f.copiedJPEG(dict) || !slices.Contains([]int{1, 2, 4, 8, 16}, r.bits) {
		return r
	}
	space := f.resolve(dict["/ColorSpace"])
	list, _ := space.(pdfArray)
	if len(list) == 4 && textOf(f.resolve(list[0])) == "/Indexed" {
		entry := f.colorComponents(f.resolve(list[1]))
		table := textOf(list[3])
		if palette, err := f.streamData(table); entry != 0 && isRef(table) && err == nil {
			r.components, r.palette, r.entry = 1, palette, entry
		}
		return r
	}
	r.components = f.colorComponents(space)
	return r
}

// colorComponents are the components of a grey or RGB colour space, 0 for another.
func (f *pdfFile) colorComponents(space pdfValue) int {
	name := textOf(space)
	if list, ok := space.(pdfArray); ok && len(list) > 1 {
		name = textOf(f.resolve(list[0]))
		if name == "/ICCBased" {
			name = map[float64]string{1: "/DeviceGray", 3: "/DeviceRGB"}[numberOf(f.resolve(f.dict(list[1])["/N"]))]
		}
	}
	return map[string]int{"/DeviceGray": 1, "/CalGray": 1, "/DeviceRGB": 3, "/CalRGB": 3}[name]
}

// digest is the digest of an image's pixels as 8-bit RGB, so that it does not depend on how a PNG's samples
// were stored; of the data itself when the colours are not read.
func (r raster) digest(data []byte) string {
	row := (r.width*r.components*r.bits + 7) / 8
	if r.components == 0 || len(data) < row*r.height {
		return hexDigest(data)
	}
	return pixelDigest(r.width, r.height, func(x, y int, rgb []byte) {
		line := data[y*row:]
		for i := range rgb {
			rgb[i] = r.sample(line, x, i)
		}
	})
}

// sample is a component (0 to 2, all the same for a grey) of a row's pixel.
func (r raster) sample(line []byte, x, component int) byte {
	if r.palette != nil {
		at := r.stored(line, x)*r.entry + min(component, r.entry-1)
		if at >= len(r.palette) {
			return 0
		}
		return r.palette[at]
	}
	value := r.stored(line, x*r.components+min(component, r.components-1))
	if r.bits < 8 {
		value = value * 255 / (1<<r.bits - 1)
	}
	return byte(value)
}

// stored is a row's sample as the data holds it, the high byte of a 16-bit one.
func (r raster) stored(line []byte, index int) int {
	switch r.bits {
	case 8:
		return int(line[index])
	case 16:
		return int(line[2*index])
	}
	at := index * r.bits
	return int(line[at/8]>>(8-r.bits-at%8)) & (1<<r.bits - 1)
}

// pixelDigest is the digest of an image's pixels, which at gives as 8-bit RGB.
func pixelDigest(width, height int, at func(x, y int, rgb []byte)) string {
	hash := sha256.New()
	row := make([]byte, 3*width)
	for y := range height {
		for x := range width {
			at(x, y, row[3*x:3*x+3])
		}
		hash.Write(row)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func hexDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// pngPixels is the digest of a PNG file's pixels as raster.digest makes it: their colours without their
// transparency, which the PDF holds in another object. It is "" for a file that cannot be read.
func pngPixels(data []byte) string {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width*config.Height > mostPixels {
		return ""
	}
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	return pixelDigest(config.Width, config.Height, pngColours(picture))
}

// pngColours reads the pixels of what png.Decode makes.
func pngColours(picture image.Image) func(x, y int, rgb []byte) {
	copied := func(pix []byte, stride, pixel, step int) func(x, y int, rgb []byte) {
		return func(x, y int, rgb []byte) {
			at := y*stride + x*pixel
			rgb[0], rgb[1], rgb[2] = pix[at], pix[at+step], pix[at+2*step]
		}
	}
	switch p := picture.(type) {
	case *image.Gray:
		return copied(p.Pix, p.Stride, 1, 0)
	case *image.Gray16:
		return copied(p.Pix, p.Stride, 2, 0)
	case *image.RGBA:
		return copied(p.Pix, p.Stride, 4, 1)
	case *image.NRGBA:
		return copied(p.Pix, p.Stride, 4, 1)
	case *image.RGBA64:
		return copied(p.Pix, p.Stride, 8, 2)
	case *image.NRGBA64:
		return copied(p.Pix, p.Stride, 8, 2)
	}
	return func(x, y int, rgb []byte) {
		if c, ok := color.NRGBAModel.Convert(picture.At(x, y)).(color.NRGBA); ok {
			rgb[0], rgb[1], rgb[2] = c.R, c.G, c.B
		}
	}
}
