// Package pagetext compares the words of a finished web page with the printed PDF: every printed word once on
// the page, in reading order and visible, and no other word. A block printed in the middle of the line stands there on the page too, and blocks
// beside each other begin at one height when print has them so (standing.go).
//
// The rules are those of the Ruby prototype that was lib/relatex/page_print/text, at its last version (tag
// ruby-page-tester-words-final, commit df3cbc1cd), one file for each of its files.
package pagetext
