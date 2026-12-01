package render_test

import (
	"bytes"
	"compress/zlib"
	"image"
	"image/color"
	"image/png"
	"io"
	"regexp"
	"strconv"
	"testing"

	"github.com/iamnikolie/kreida/internal/render"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pngOf(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}

	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))

	return b.Bytes()
}

func TestWritePDFMakesAPageOfOneSizeForEachPicture(t *testing.T) {
	pages := [][]byte{
		pngOf(t, 4, 3, color.NRGBA{255, 0, 0, 255}),
		pngOf(t, 2, 2, color.NRGBA{0, 0, 255, 0}), // transparent: comes out white
		pngOf(t, 8, 5, color.NRGBA{0, 128, 0, 255}),
	}

	var out bytes.Buffer
	require.NoError(t, render.WritePDF(&out, pages))

	pdf := out.Bytes()
	assert.True(t, bytes.HasPrefix(pdf, []byte("%PDF-1.4\n")))
	assert.True(t, bytes.HasSuffix(pdf, []byte("%%EOF\n")))
	assert.Contains(t, string(pdf), "/Type /Pages /Count 3 /Kids [ 3 0 R 6 0 R 9 0 R ]")
	assert.Len(t, regexp.MustCompile(`/Type /Page /Parent 2 0 R /MediaBox \[0 0 1440 900\]`).FindAll(pdf, -1), 3)

	// every cross-reference entry points at the start of its object
	m := regexp.MustCompile(`(?s)\nstartxref\n(\d+)\n`).FindSubmatch(pdf)
	require.NotNil(t, m)
	xref, _ := strconv.Atoi(string(m[1]))
	require.True(t, bytes.HasPrefix(pdf[xref:], []byte("xref\n0 12\n")))

	entries := regexp.MustCompile(`(\d{10}) 00000 n `).FindAllSubmatch(pdf[xref:], -1)
	require.Len(t, entries, 11)

	for i, e := range entries {
		off, _ := strconv.Atoi(string(e[1]))
		assert.True(t, bytes.HasPrefix(pdf[off:], []byte(strconv.Itoa(i+1)+" 0 obj\n")), "object %d", i+1)
	}

	// the second picture's pixels, inflated, are white
	img := regexp.MustCompile(`(?s)8 0 obj\n<< /Type /XObject /Subtype /Image /Width 2 /Height 2 .*? /Length (\d+) >>\nstream\n`).FindSubmatchIndex(pdf)
	require.NotNil(t, img)
	n, _ := strconv.Atoi(string(pdf[img[2]:img[3]]))
	z, err := zlib.NewReader(bytes.NewReader(pdf[img[1] : img[1]+n]))
	require.NoError(t, err)
	raw, err := io.ReadAll(z)
	require.NoError(t, err)
	assert.Equal(t, bytes.Repeat([]byte{255}, 2*2*3), raw)
}

func TestWritePDFRefusesNoPagesAndABrokenPicture(t *testing.T) {
	require.Error(t, render.WritePDF(io.Discard, nil))
	require.ErrorContains(t, render.WritePDF(io.Discard, [][]byte{pngOf(t, 1, 1, color.Black), []byte("no png")}), "page 2")
}
