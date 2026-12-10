package ui

import (
	"math"
	"sync"

	"gioui.org/f32"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

const conciergeHatPath = "M61.338 41.881c-1.663-3.873-5.663-4.015-11.069-3.241c.041-9.028 1.562-17.65 4.452-27.072c1.344-3.374-8.67-9.501-22.72-9.567c-14.05.066-24.065 6.192-22.721 9.566c2.873 9.365 4.384 18.047 4.438 27.07c-5.399-.771-9.394-.627-11.057 3.243C-.961 49.077 10.487 62 32 62c21.514 0 32.961-12.923 29.338-20.119m-48.856 5.962s1.357-4.745 1.14-7.254c11.804 10.624 24.954 10.624 36.757 0c.045 2.56 1.139 7.254 1.139 7.254c-11.62 11.057-27.415 11.057-39.036 0"

const conciergeMoustachePath = "M476.719,182.854c-32.563-12.953-50.188,5.063-57.219,14.328c-7.344,9.75-4.156,26.391-1.031,19.313 c4.625-14.906,28.688-14.906,36.438,0c7.781,14.922-4.781,31.375-22.5,33.766c-23.25,3.141-32.906-16.172-46.875-31.875 c-13.969-15.688-35.094-33.063-65.719-41.922c-19.875-5.75-46.656-1.141-63.813,14.828c-17.125-15.969-43.938-20.578-63.813-14.828 c-30.625,8.859-51.719,26.234-65.719,41.922c-13.938,15.703-23.594,35.016-46.875,31.875c-17.688-2.391-30.281-18.844-22.5-33.766 c7.75-14.906,31.813-14.906,36.469,0c3.094,7.078,6.281-9.563-1.063-19.313c-7-9.266-24.656-27.281-57.219-14.328 C3.563,195.464-8.625,242.089,6.406,274.558c20.938,45.281,80.406,68.219,142.719,62.484c44.156-4.063,78.844-30.016,106.875-72.5 c28.031,42.484,62.719,68.438,106.875,72.5c62.313,5.734,121.781-17.203,142.719-62.484 C520.625,242.089,508.438,195.464,476.719,182.854z"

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
	m := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(f32.Pt(56.3, 248.4))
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
