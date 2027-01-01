package pdftag

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/overload"
)

// pdfFile is a PDF as qpdf's JSON (version 2) shows it: every object by its key ("obj:N 0 R"),
// values in qpdf's notation (names "/N", text strings "u:…", binary "b:HEX", references
// "N 0 R"), stream data read on demand (streamData) and kept once read, images excluded. A
// conversion's PDF holds every figure's image data (papers4 0950: 5 GB inline, 24 GB in
// encoding/json's values); the tagger reads the text streams only. Changes are collected in patch
// and written by qpdf.
type pdfFile struct {
	qpdf       string
	path       string
	objects    qpdfObjects
	maxID      int
	patch      qpdfObjects
	cache      map[string][]byte // the streams read, by object key (images excluded)
	prefetched bool              // every non-image stream was fetched once
}

// page is one page of the document: its object, its resources and its content.
type page struct {
	ref       string
	dict      pdfDict
	resources pdfDict
	inherited pdfDict // page geometry from /Pages ancestors, separate from the leaf dictionary
}

// readCopy reads the PDF from a copy without object streams, which the patch is applied to:
// qpdf's --update-from-json drops the update of an object stored in an object stream when nothing
// listed before it in the patch refers to it (papers4 1005: a figure's CIDFont kept no
// CIDToGIDMap). The copy draws the same; only its object numbers differ from the original's.
func readCopy(qpdf, path, copyPath string) (*pdfFile, error) {
	output, err := overload.Command(qpdf, "--object-streams=disable", path, copyPath).CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 3) {
		_ = os.Remove(copyPath)
		return nil, fmt.Errorf("qpdf --object-streams=disable %s: %w: %s", path, err, bytes.TrimSpace(output))
	}
	file, err := readPDF(qpdf, copyPath)
	if err != nil {
		_ = os.Remove(copyPath)
	}
	return file, err
}

// readPDF reads the PDF through qpdf's JSON.
func readPDF(qpdf, path string) (*pdfFile, error) {
	header, objects, err := readQPDF(qpdf, path, false)
	if err != nil {
		return nil, err
	}
	return &pdfFile{qpdf: qpdf, path: path, objects: objects, maxID: header.MaxID, patch: qpdfObjects{}}, nil
}

func objectKey(ref string) string { return "obj:" + ref }

// entry returns an owned snapshot, preferring the patched object.
func (f *pdfFile) entry(ref string) qpdfObject {
	return f.lookup(ref).clone()
}

func (f *pdfFile) lookup(ref string) qpdfObject {
	key := objectKey(ref)
	if patched, ok := f.patch[key]; ok {
		return patched
	}
	return f.objects[key]
}

// isRef reports whether the qpdf spelling is an indirect reference.
func isRef(text string) bool {
	return strings.HasSuffix(text, " R") && !strings.HasPrefix(text, "/") && !strings.Contains(text, ":")
}

// resolve follows a reference to its value (a stream's dictionary for a stream).
func (f *pdfFile) resolve(value pdfValue) pdfValue {
	for range 32 {
		ref := textOf(value)
		if !isRef(ref) {
			return clonePDFValue(value)
		}
		entry := f.lookup(ref)
		if entry.stream != nil {
			return clonePDFDict(entry.stream.Dict)
		}
		value = entry.value
	}
	return nil
}

// dict resolves a value to a dictionary (nil when it is none).
func (f *pdfFile) dict(value pdfValue) pdfDict {
	resolved, _ := f.resolve(value).(pdfDict)
	return resolved
}

func (f *pdfFile) refDict(ref string) pdfDict {
	return f.dict(pdfStringValue(ref))
}

// array resolves a value to an array.
func (f *pdfFile) array(value pdfValue) pdfArray {
	resolved, _ := f.resolve(value).(pdfArray)
	return resolved
}

// streamData is a stream's decoded data: read alone, from a PDF whose objects are already read
// (a patched stream's data is in the patch). The first read fetches every stream that is not an
// image in one qpdf call and keeps them (prefetchStreams): a form painted at many CTMs, a page
// read by every pass and the glyph procedures of a Type 3 font would otherwise run qpdf over the
// whole PDF for each read (papers2 0351: 2250 runs, 270 s). An image is read alone and never
// kept: papers4 0950's image data must not stay in memory (a11y-108).
func (f *pdfFile) streamData(ref string) ([]byte, error) {
	if patched, ok := f.patch[objectKey(ref)]; ok {
		return base64.StdEncoding.DecodeString(patched.stream.encodedData())
	}
	if data, ok := f.cache[objectKey(ref)]; ok {
		return slices.Clone(data), nil
	}
	if stream := f.entry(ref).stream; stream != nil && stream.Data != nil {
		return base64.StdEncoding.DecodeString(*stream.Data)
	}
	if !f.prefetched {
		f.prefetched = true
		// A failed prefetch leaves the requested stream to be read alone below.
		_ = f.prefetchStreams()
		if data, ok := f.cache[objectKey(ref)]; ok {
			return slices.Clone(data), nil
		}
	}
	return f.readStream(ref)
}

// readStream runs qpdf for one stream's decoded data; a stream that is not an image is kept.
func (f *pdfFile) readStream(ref string) ([]byte, error) {
	objects, err := jsonObjects(f.qpdf, f.path, true, objectKey(ref))
	if err != nil {
		return nil, err
	}
	stream := objects[objectKey(ref)].stream
	if stream == nil || stream.Data == nil {
		return nil, fmt.Errorf("%s is not a stream", ref)
	}
	data, err := base64.StdEncoding.DecodeString(*stream.Data)
	if err != nil {
		return nil, err
	}
	if f.refDict(ref).text("/Subtype") != "/Image" {
		f.store(ref, data)
	}
	return data, nil
}

// prefetchBatch is the objects one prefetch qpdf run asks for, which bounds its argument list.
const prefetchBatch = 1024

// prefetchStreams reads every stream that is not an image in as many qpdf runs as the batch
// needs (usually one) and keeps the data. Images are left out: they are the memory a11y-108
// bounded (papers4 0950).
func (f *pdfFile) prefetchStreams() error {
	var keys []string
	for key, value := range f.objects {
		if _, patched := f.patch[key]; patched {
			continue
		}
		if value.stream != nil && value.stream.Dict.text("/Subtype") != "/Image" {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for start := 0; start < len(keys); start += prefetchBatch {
		end := min(start+prefetchBatch, len(keys))
		objects, err := jsonObjects(f.qpdf, f.path, true, keys[start:end]...)
		if err != nil {
			return err
		}
		for _, key := range keys[start:end] {
			stream := objects[key].stream
			if stream == nil || stream.Data == nil {
				continue
			}
			data, err := base64.StdEncoding.DecodeString(*stream.Data)
			if err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			f.store(strings.TrimPrefix(key, "obj:"), data)
		}
	}
	return nil
}

// store keeps a stream's decoded data by its reference.
func (f *pdfFile) store(ref string, data []byte) {
	if f.cache == nil {
		f.cache = map[string][]byte{}
	}
	f.cache[objectKey(ref)] = slices.Clone(data)
}

// add creates an object and returns its reference.
func (f *pdfFile) add(value pdfValue) string {
	f.maxID++
	ref := strconv.Itoa(f.maxID) + " 0 R"
	f.set(ref, value)
	return ref
}

// addStream creates a stream object.
func (f *pdfFile) addStream(dict pdfDict, data []byte) string {
	f.maxID++
	ref := strconv.Itoa(f.maxID) + " 0 R"
	f.setStream(ref, dict, data)
	return ref
}

// set replaces an object's value.
func (f *pdfFile) set(ref string, value pdfValue) {
	f.patch[objectKey(ref)] = qpdfObject{value: clonePDFValue(value)}
}

// setStream replaces a stream; its data is given unfiltered and qpdf compresses it.
func (f *pdfFile) setStream(ref string, dict pdfDict, data []byte) {
	clean := clonePDFDict(dict)
	if clean == nil {
		clean = pdfDict{}
	}
	delete(clean, "/Filter")
	delete(clean, "/DecodeParms")
	delete(clean, "/Length")
	encoded := base64.StdEncoding.EncodeToString(data)
	f.patch[objectKey(ref)] = qpdfObject{stream: &qpdfStream{Dict: clean, Data: &encoded}}
}

// root is the document catalog's reference.
func (f *pdfFile) root() string {
	return f.objects["trailer"].dictionary().text("/Root")
}

// pages lists the pages in order with their inherited resources and geometry.
func (f *pdfFile) pages() []page {
	var pages []page
	var walk func(node pdfValue, resources, inherited pdfDict, depth int)
	walk = func(node pdfValue, resources, inherited pdfDict, depth int) {
		dict := f.dict(node)
		if dict == nil || depth > 64 {
			return
		}
		if own := f.dict(dict["/Resources"]); own != nil {
			resources = own
		}
		if dict.text("/Type") == "/Page" {
			ref := textOf(node)
			pages = append(pages, page{ref: ref, dict: dict, resources: resources, inherited: inherited})
			return
		}
		geometry := copyDict(inherited)
		for _, key := range []string{"/MediaBox", "/CropBox", "/Rotate"} {
			if value := dict[key]; value != nil {
				geometry[key] = value
			}
		}
		for _, kid := range f.array(dict["/Kids"]) {
			walk(kid, resources, geometry, depth+1)
		}
	}
	walk(f.refDict(f.root())["/Pages"], nil, nil, 0)
	return pages
}

// contentData is a page's content, its streams joined.
func (f *pdfFile) contentData(p page) ([]byte, error) {
	contents := p.dict["/Contents"]
	refs := pdfArray{contents}
	if list, ok := f.resolve(contents).(pdfArray); ok {
		refs = list
	}
	var data []byte
	for _, ref := range refs {
		text := textOf(ref)
		part, err := f.streamData(text)
		if err != nil {
			return nil, err
		}
		data = append(append(data, part...), '\n')
	}
	return data, nil
}

// patchJSON is the patch as qpdf's JSON with the objects in ascending number: qpdf dropped
// updates of existing objects listed after new objects that refer to them (encoding/json's
// sorted keys put obj:1000 before obj:107; slides 0005 and 0018 lost pages' updates).
func (f *pdfFile) patchJSON() ([]byte, error) {
	keys := make([]string, 0, len(f.patch))
	for key := range f.patch {
		keys = append(keys, key)
	}
	// The pages first, then every other object in ascending number: qpdf dropped the updates of a
	// page's annotations listed before the page (their structure keys), as it dropped those of
	// pages listed after new objects referring to them.
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(f.patchRank(a), f.patchRank(b)), cmp.Compare(objectNumber(a), objectNumber(b)))
	})
	var out bytes.Buffer
	out.WriteString(`{"qpdf":[{"jsonversion":2,"pushedinheritedpageresources":false,"calledgetallpages":false},{`)
	for index, key := range keys {
		value, err := f.patch[key].MarshalJSON()
		if err != nil {
			return nil, err
		}
		if index > 0 {
			out.WriteByte(',')
		}
		fmt.Fprintf(&out, "%q:%s", key, value)
	}
	out.WriteString("}]}")
	return out.Bytes(), nil
}

// patchRank orders the patch: 0 for a page, 1 for any other object.
func (f *pdfFile) patchRank(key string) int {
	if f.patch[key].dictionary().text("/Type") == "/Page" {
		return 0
	}
	return 1
}

// objectNumber is the number of an "obj:N 0 R" key.
func objectNumber(key string) int {
	text, _, _ := strings.Cut(strings.TrimPrefix(key, "obj:"), " ")
	number, _ := strconv.Atoi(text)
	return number
}

// write applies the patch with qpdf and writes the result as PDF 2.0; qpdf's warnings are
// returned.
func (f *pdfFile) write(output, scratch string) (string, error) {
	data, err := f.patchJSON()
	if err != nil {
		return "", fmt.Errorf("patch: %w", err)
	}
	patchFile := scratch + ".patch.json"
	defer func() { _ = os.Remove(patchFile) }()
	if err = os.WriteFile(patchFile, data, 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", patchFile, err)
	}
	run := overload.Command(f.qpdf, f.path, "--update-from-json="+patchFile, "--force-version=2.0",
		"--object-streams=generate", output)
	message, err := run.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 3) {
		return "", fmt.Errorf("qpdf --update-from-json: %w: %s", err, bytes.TrimSpace(message))
	}
	return string(bytes.TrimSpace(message)), nil
}
