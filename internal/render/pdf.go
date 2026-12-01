package render

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// A PDF page is the 1920x1200 screenshot at 96 dpi: 1440x900 points.
const (
	PageWidth  = 1440
	PageHeight = 900
)

// PDF opens each page address in headless Chrome, shoots it as PNG does, and writes the pictures as the pages of one
// PDF, in order. The file appears only when every page is drawn.
func PDF(chrome string, pageURLs []string, out string) error {
	tmp, err := os.MkdirTemp("", "kreida-pdf-")
	if err != nil {
		return fmt.Errorf("render.PDF: %w", err)
	}

	defer os.RemoveAll(tmp)

	pages := make([][]byte, 0, len(pageURLs))

	for i, u := range pageURLs {
		shot := filepath.Join(tmp, fmt.Sprintf("%d.png", i+1))
		if err := shoot(context.Background(), chrome, u, shot, "--window-size=1920,1200"); err != nil {
			return fmt.Errorf("page %d: %w", i+1, err)
		}

		b, err := os.ReadFile(shot)
		if err != nil {
			return fmt.Errorf("render.PDF: %w", err)
		}

		pages = append(pages, b)
	}

	f, err := os.CreateTemp(filepath.Dir(out), ".kreida-*.pdf")
	if err != nil {
		return fmt.Errorf("render.PDF: %w", err)
	}

	defer os.Remove(f.Name())

	if err := WritePDF(f, pages); err != nil {
		f.Close()

		return err
	}

	// a temp file is private; the PDF is an ordinary file, as a PNG is
	if err := f.Chmod(0o644); err != nil {
		f.Close()

		return fmt.Errorf("render.PDF: %w", err)
	}

	if err := f.Close(); err != nil {
		return fmt.Errorf("render.PDF: %w", err)
	}

	return os.Rename(f.Name(), out)
}

// WritePDF writes PNG pictures as a PDF, one picture filling each PageWidth x PageHeight page. A picture is stored as
// its RGB pixels, deflated, over white where it is transparent.
func WritePDF(w io.Writer, pngs [][]byte) error {
	if len(pngs) == 0 {
		return errors.New("render.WritePDF: no pages")
	}

	p := &pdf{w: bufio.NewWriter(w)}

	// objects: 1 catalog, 2 page tree, then page, contents and image for each picture
	var kids strings.Builder
	for i := range pngs {
		fmt.Fprintf(&kids, "%d 0 R ", 3+3*i)
	}

	p.printf("%%PDF-1.4\n%%\xe2\xe3\xcf\xd3\n")
	p.object("<< /Type /Catalog /Pages 2 0 R >>")
	p.object(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [ %s] >>", len(pngs), kids.String()))

	for i, b := range pngs {
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return fmt.Errorf("render.WritePDF: page %d: %w", i+1, err)
		}

		pix, err := rgb(img)
		if err != nil {
			return fmt.Errorf("render.WritePDF: page %d: %w", i+1, err)
		}

		n := 3 + 3*i
		draw := fmt.Sprintf("q %d 0 0 %d 0 0 cm /Im Do Q", PageWidth, PageHeight)
		size := img.Bounds().Size()

		p.object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Resources << /XObject << /Im %d 0 R >> >> /Contents %d 0 R >>",
			PageWidth, PageHeight, n+2, n+1))
		p.stream("", []byte(draw))
		p.stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode",
			size.X, size.Y), pix)
	}

	xref := p.n
	p.printf("xref\n0 %d\n0000000000 65535 f \n", len(p.offsets)+1)

	for _, off := range p.offsets {
		p.printf("%010d 00000 n \n", off)
	}

	p.printf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(p.offsets)+1, xref)

	if p.err != nil {
		return fmt.Errorf("render.WritePDF: %w", p.err)
	}

	return p.w.Flush()
}

// rgb returns the deflated RGB rows of a picture, composed over white.
func rgb(img image.Image) ([]byte, error) {
	var buf bytes.Buffer

	z := zlib.NewWriter(&buf)
	r := img.Bounds()
	row := make([]byte, 3*r.Dx())

	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			// premultiplied 16-bit channels: over white adds what the alpha leaves out
			cr, cg, cb, ca := img.At(x, y).RGBA()
			i := 3 * (x - r.Min.X)
			row[i], row[i+1], row[i+2] = byte((cr+0xffff-ca)>>8), byte((cg+0xffff-ca)>>8), byte((cb+0xffff-ca)>>8)
		}

		if _, err := z.Write(row); err != nil {
			return nil, err
		}
	}

	if err := z.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// pdf writes numbered objects and remembers where each starts, for the cross-reference table.
type pdf struct {
	w       *bufio.Writer
	n       int
	offsets []int
	err     error
}

func (p *pdf) printf(format string, args ...any) {
	if p.err != nil {
		return
	}

	k, err := fmt.Fprintf(p.w, format, args...)
	p.n += k
	p.err = err
}

func (p *pdf) object(body string) {
	p.offsets = append(p.offsets, p.n)
	p.printf("%d 0 obj\n%s\nendobj\n", len(p.offsets), body)
}

func (p *pdf) stream(dict string, data []byte) {
	p.offsets = append(p.offsets, p.n)
	p.printf("%d 0 obj\n<< %s /Length %d >>\nstream\n", len(p.offsets), dict, len(data))

	if p.err == nil {
		k, err := p.w.Write(data)
		p.n += k
		p.err = err
	}

	p.printf("\nendstream\nendobj\n")
}
