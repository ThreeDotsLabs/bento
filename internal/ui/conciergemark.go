package ui

import (
	"math"
	"sync"

	"gioui.org/f32"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

const conciergeHatPath = "M61.338 41.881c-1.663-3.873-5.663-4.015-11.069-3.241c.041-9.028 1.562-17.65 4.452-27.072c1.344-3.374-8.67-9.501-22.72-9.567c-14.05.066-24.065 6.192-22.721 9.566c2.873 9.365 4.384 18.047 4.438 27.07c-5.399-.771-9.394-.627-11.057 3.243C-.961 49.077 10.487 62 32 62c21.514 0 32.961-12.923 29.338-20.119m-48.856 5.962s1.357-4.745 1.14-7.254c11.804 10.624 24.954 10.624 36.757 0c.045 2.56 1.139 7.254 1.139 7.254c-11.62 11.057-27.415 11.057-39.036 0"

const conciergeMoustachePath = "M55.156 248.581c1.436-7.967-2.535-15.098-10.912-14.423c-11.363.917-19.27 24.568 4.904 32.438c19.818 6.453 34.247-8.485 57.08-31.534c51.017-51.5 112.62-56.495 150.188-4.506c15.484-28.493 76.52-75.99 169.716 22.532c34.236 36.192 64.826 2.156 48.067-16.523c-7.624-8.497-22.525 3.369-15.021 12.016h-1.503c-34.978-31.02 38.085-60.006 52.563-7.51c14.96 79.017-68.393 91.862-135.167 63.077c-129.057-64.588-130.434-47.237-255.335 6.009c-38.332 15.713-85.277 6.735-104.227-11.434c-22.507-21.578-21.115-72.856 8.103-83.188c29.82-11.962 55.048 13.647 31.544 33.046"

const conciergeMarkBox = 512

func conciergeHat() vectorGlyph {
	const scale = 5.6
	m := f32.Affine2D{}.
		Scale(f32.Point{}, f32.Pt(scale, scale)).
		Rotate(f32.Pt(32*scale, 32*scale), -12*math.Pi/180).
		Offset(f32.Pt(63.4, -9.3))
	return mustVector(conciergeHatPath, 64).transformed(m, conciergeMarkBox)
}

func conciergeMoustache() vectorGlyph {
	const scale = 0.78
	m := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(f32.Pt(56.3, 263.7))
	return mustVector(conciergeMoustachePath, 512).transformed(m, conciergeMarkBox)
}

func conciergeMark() vectorGlyph {
	hat, moustache := conciergeHat(), conciergeMoustache()
	return vectorGlyph{segs: append(hat.segs, moustache.segs...), box: conciergeMarkBox}
}

var conciergeMarkIcon = sync.OnceValue(func() *widget.Icon {
	ic, err := widget.NewIcon(conciergeMark().iconVG())
	if err != nil {
		panic(err)
	}
	return ic
})

func init() {
	kit.ConciergeGlyph = conciergeMarkIcon
}
