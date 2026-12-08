package desktop

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// portalLogo is the complete Oatmeal Studios wordmark and illustration, cropped from the second portal screenshot at twice its display size.
//
//go:embed assets/oatmeal-studios.png
var portalLogo []byte

var (
	portalGold      = opaqueRGB(0xffcc67)
	portalGray      = opaqueRGB(0xdddddd)
	portalInk       = opaqueRGB(0x181818)
	portalRed       = opaqueRGB(0xa31616) // Darker than the reference red for contrast on gray.
	portalBorder    = opaqueRGB(0x666666)
	portalHighlight = opaqueRGB(0xffffff)
	portalButton    = opaqueRGB(0xd4d0c8)
	portalHover     = opaqueRGB(0xe7e2d8)
	portalMuted     = opaqueRGB(0x595651)
)

// opaqueRGB converts a 24-bit sRGB color to an opaque Gio paint color.
func opaqueRGB(rgb uint32) color.NRGBA {
	return color.NRGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 255}
}

// newPortalTheme returns a window-local Gio theme so report controls share the portal palette and a text shaper.
func newPortalTheme() *material.Theme {
	theme := material.NewTheme()
	theme.Palette = material.Palette{Bg: portalGray, Fg: portalInk, ContrastBg: portalGold, ContrastFg: portalInk}
	return theme
}

// loadPortalLogo decodes the embedded wordmark once for display and returns any PNG decoding error.
func loadPortalLogo() (widget.Image, error) {
	img, err := png.Decode(bytes.NewReader(portalLogo))
	if err != nil {
		return widget.Image{}, err
	}
	// Keep the banner size in dp while giving Gio a sharper image on high-DPI displays.
	const logoScale = 0.5
	return widget.Image{Src: paint.NewImageOp(img), Scale: logoScale, Fit: widget.ScaleDown, Position: layout.NW}, nil
}

// layoutPortalWindow draws the shared masthead and lays content out in the remaining viewport.
func layoutPortalWindow(gtx layout.Context, theme *material.Theme, logo widget.Image, content layout.Widget) layout.Dimensions {
	paint.FillShape(gtx.Ops, theme.Bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			// Gio measures the masthead before painting the gold band behind it across the full width.
			return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Min
				paint.FillShape(gtx.Ops, portalGold, clip.Rect{Max: size}.Op())
				return layout.Dimensions{Size: size}
			}, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(logo.Layout),
						layout.Rigid(material.Caption(theme, "OAT ROYALTY").Layout),
					)
				})
			})
		}),
		layout.Flexed(1, content),
	)
}

// portalHeading returns a compact, bold red section label at the requested text size.
func portalHeading(theme *material.Theme, size unit.Sp, title string) material.LabelStyle {
	label := material.Label(theme, size, title)
	label.Color = portalRed
	label.Font.Weight = font.Bold
	return label
}

// portalSurface draws a square frame around content and returns its dimensions including the frame.
// Different edge colors create a bevel; equal colors create a flat border.
func portalSurface(gtx layout.Context, fill, leading, trailing color.NRGBA, content layout.Widget) layout.Dimensions {
	const border unit.Dp = 1
	// Gio lays out the inset content first, so the frame also fits wrapped labels and scrollable panels.
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		edge := image.Pt(gtx.Dp(border), gtx.Dp(border))
		paint.FillShape(gtx.Ops, trailing, clip.Rect{Max: size}.Op())
		if leading != trailing {
			paint.FillShape(gtx.Ops, leading, clip.Rect{Max: size.Sub(edge)}.Op())
		}
		paint.FillShape(gtx.Ops, fill, clip.Rect{Min: edge, Max: size.Sub(edge)}.Op())
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(border).Layout(gtx, content)
	})
}

// portalAction returns a layout widget for a beveled button with the given state and label.
// The layout context controls whether the button is interactive.
func portalAction(theme *material.Theme, button *widget.Clickable, title string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		// Let Gio retain pointer and keyboard interaction while we draw the portal's button face.
		return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			fill, topLeft, bottomRight, ink := portalButton, portalHighlight, portalBorder, theme.Fg
			switch {
			case !gtx.Enabled():
				fill, topLeft, ink = theme.Bg, portalBorder, portalMuted
			case button.Pressed():
				topLeft, bottomRight = bottomRight, topLeft
			case gtx.Focused(button):
				fill, topLeft, bottomRight = portalHover, portalRed, portalRed
			case button.Hovered():
				fill = portalHover
			}
			label := material.Body2(theme, title)
			label.Font.Weight, label.Color, label.Alignment = font.Bold, ink, text.Middle
			return portalSurface(gtx, fill, topLeft, bottomRight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Center.Layout(gtx, label.Layout)
				})
			})
		})
	}
}
