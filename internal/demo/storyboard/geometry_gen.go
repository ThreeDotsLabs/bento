package storyboard

import "gioui.org/f32"

var Geometry = map[string]Geom{
	"by-hand":         {Stop: Part{-0.0255, 0.0400, 1.0115, 0.8400}, Panel: f32.Pt(0.0, 0.0)},
	"plan":            {Stop: Part{-0.0229, -0.2333, 0.6250, 1.2333}, Panel: f32.Pt(0.0, 0.0)},
	"sandbox-says-no": {Stop: Part{-0.0028, -0.1351, 0.9121, 1.2432}, Panel: f32.Pt(395.5, -74.0)},
	"comment-waits":   {Stop: Part{-0.1130, -0.2456, 1.1130, 1.2456}, Panel: f32.Pt(0.0, 0.0)},
	"chapter-2":       {Stop: Part{0.0000, 0.0000, 0.0000, 0.0000}, Panel: f32.Pt(-308.0, -39.0)},
	"note-reaches":    {Stop: Part{-0.0132, 0.1250, 0.7524, 0.8571}, Panel: f32.Pt(0.0, 0.0)},
	"one-press":       {Stop: Part{-0.0294, -0.2456, 1.0294, 1.2456}, Panel: f32.Pt(0.0, 0.0)},
}
