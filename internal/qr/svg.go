package qr

import (
	"fmt"
	"html"
	"html/template"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// RenderSVG renders a compact, accessible inline SVG QR code without CGO or external CDNs.
func RenderSVG(content, ariaLabel string) (template.HTML, error) {
	q, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return "", fmt.Errorf("generate qr matrix: %w", err)
	}
	q.DisableBorder = false
	bitmap := q.Bitmap()
	size := len(bitmap)
	if size == 0 {
		return "", fmt.Errorf("empty qr matrix")
	}

	var path strings.Builder
	for y, row := range bitmap {
		for x, dark := range row {
			if dark {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x, y)
			}
		}
	}

	escapedLabel := html.EscapeString(ariaLabel)
	svg := fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="%s" class="h-36 w-36 rounded-lg border border-[#D8DFD4] bg-white"><rect width="%d" height="%d" fill="#FFFFFF"/><path d="%s" fill="#141A17"/></svg>`,
		size, size, escapedLabel, size, size, path.String(),
	)
	return template.HTML(svg), nil
}
