package pdffonts

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
)

// addBlank adds a glyph without ink or width to a Type 1 program's CharStrings: the first entry of the dictionary, with
// the names the program gives the operators around a glyph's bytes (RD and ND, or -| and |-).
func (t *Type1) addBlank(name string) error {
	const skipped = 4 // the random bytes before the private part
	private := decrypt(binaryOf(t.Binary), eexecKey, 0)
	at := charStringsAt.FindIndex(private)
	if at == nil || len(private) < skipped {
		return errors.New("a Type 1 program without CharStrings")
	}
	lenIV := 4
	if match := privateLenIV.FindSubmatch(private); match != nil {
		lenIV, _ = strconv.Atoi(string(match[1]))
	}
	slash := bytes.IndexByte(private[at[1]:], '/')
	reader := &charStringReader{data: private, at: at[1]}
	_, glyph, ok := reader.next()
	if !ok || slash < 0 {
		return errors.New("a Type 1 program without glyphs")
	}
	entry := at[1] + slash
	read := bytes.Fields(private[entry : reader.at-len(glyph)])
	line := bytes.IndexAny(private[reader.at:], "\r\n")
	if len(read) != 3 || line < 0 {
		return errors.New("a Type 1 glyph written in an unknown way")
	}
	count, err := strconv.Atoi(string(bytes.Fields(private[at[0]:at[1]])[1]))
	if err != nil {
		return err
	}
	blank := encrypt(append(make([]byte, lenIV), 139, 139, 13, 14), charStringKey) // 0 0 hsbw endchar
	var out bytes.Buffer
	out.Write(private[:at[0]])
	fmt.Fprintf(&out, "/CharStrings %d", count+1)
	out.Write(private[at[1]:entry])
	fmt.Fprintf(&out, "/%s %d %s ", name, len(blank), read[2])
	out.Write(blank)
	out.Write(private[reader.at : reader.at+line+1])
	out.Write(private[entry:])
	t.Binary = encrypt(out.Bytes(), eexecKey)
	return nil
}

// The keys of a Type 1 program's private part and of its glyphs.
const (
	eexecKey      = 55665
	charStringKey = 4330
)

// encrypt is decrypt's inverse; the first bytes of plain are the random ones a reader skips.
func encrypt(plain []byte, r uint16) []byte {
	cipher := make([]byte, len(plain))
	for index, p := range plain {
		c := p ^ byte(r>>8)
		cipher[index] = c
		r = (uint16(c)+r)*52845 + 22719
	}
	return cipher
}
