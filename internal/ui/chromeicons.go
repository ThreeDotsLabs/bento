package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"sync"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/ThreeDotsLabs/bento/internal/appicon"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func registerChromeIcons(ic *kit.IconSet) {
	kit.SpaceGlyphData = func(path string) []byte {
		segs, err := parseSVGPath(path)
		if err != nil {
			return nil
		}
		return vectorGlyph{segs: segs, box: 256}.iconVG()
	}
	own := map[*widget.Icon]string{ic.Speed: "gauge", ic.Database: "database", ic.Feedback: "feedback", ic.Uncommitted: "commit-dashed"}
	kit.IconReplacement = func(icon *widget.Icon) []byte {
		name, ok := own[icon]
		if !ok {
			src := kit.IconSource(icon)
			if src == nil {
				return nil
			}
			if name, ok = outlineOf[src]; !ok {
				return nil
			}
		}
		return outlineData(name)
	}
}

var outlineDatas sync.Map

func outlineData(name string) []byte {
	if d, ok := outlineDatas.Load(name); ok {
		return d.([]byte)
	}
	d := mustVector(chromeIconPaths[name], 256).iconVG()
	outlineDatas.Store(name, d)
	return d
}

var outlineIcons sync.Map

func outlineIcon(name string) *widget.Icon {
	if ic, ok := outlineIcons.Load(name); ok {
		return ic.(*widget.Icon)
	}
	ic, err := widget.NewIcon(outlineData(name))
	if err != nil {
		panic(err)
	}
	outlineIcons.Store(name, ic)
	return ic
}

var outlineOf = map[*byte]string{
	&icons.ActionAccountCircle[0]:         "user-circle",
	&icons.ActionBuild[0]:                 "wrench",
	&icons.ActionChromeReaderMode[0]:      "book-open",
	&icons.ActionCode[0]:                  "code",
	&icons.ActionCompareArrows[0]:         "git-diff",
	&icons.ActionDNS[0]:                   "hard-drives",
	&icons.ActionDelete[0]:                "trash",
	&icons.ActionExtension[0]:             "puzzle-piece",
	&icons.ActionHistory[0]:               "clock-counter-clockwise",
	&icons.ActionHome[0]:                  "house",
	&icons.ActionInfoOutline[0]:           "info",
	&icons.ActionLanguage[0]:              "globe",
	&icons.ActionList[0]:                  "list",
	&icons.ActionLock[0]:                  "lock",
	&icons.ActionLockOpen[0]:              "lock-open",
	&icons.ActionOpenInNew[0]:             "arrow-square-out",
	&icons.ActionPictureInPicture[0]:      "picture-in-picture",
	&icons.ActionSearch[0]:                "magnifying-glass",
	&icons.ActionSettings[0]:              "gear",
	&icons.ActionSettingsApplications[0]:  "gear-six",
	&icons.ActionSettingsEthernet[0]:      "arrows-out-line-horizontal",
	&icons.ActionSubject[0]:               "article",
	&icons.ActionSupervisorAccount[0]:     "users",
	&icons.ActionSwapHoriz[0]:             "arrows-left-right",
	&icons.ActionTOC[0]:                   "list-dashes",
	&icons.ActionTrendingUp[0]:            "trend-up",
	&icons.ActionVerifiedUser[0]:          "shield-check",
	&kit.ShieldOffIcon()[0]:               "shield-slash",
	&icons.ActionViewAgenda[0]:            "cards",
	&icons.ActionViewColumn[0]:            "columns",
	&icons.ActionViewList[0]:              "list-bullets",
	&icons.ActionViewModule[0]:            "squares-four",
	&icons.ActionViewStream[0]:            "rows",
	&icons.ActionVisibility[0]:            "eye",
	&icons.ActionVisibilityOff[0]:         "eye-slash",
	&icons.AVPause[0]:                     "pause",
	&icons.AVPauseCircleOutline[0]:        "pause-circle",
	&icons.AVPlayArrow[0]:                 "play",
	&icons.AVReplay[0]:                    "arrows-clockwise",
	&icons.AVStop[0]:                      "stop",
	&icons.AVVolumeOff[0]:                 "speaker-slash",
	&icons.AVVolumeUp[0]:                  "speaker-high",
	&icons.CommunicationCallMerge[0]:      "git-merge",
	&icons.CommunicationCallSplit[0]:      "git-branch",
	&icons.CommunicationComment[0]:        "chat-text",
	&icons.CommunicationVPNKey[0]:         "key",
	&icons.ContentAdd[0]:                  "plus",
	&icons.ContentContentCopy[0]:          "copy",
	&icons.ContentFilterList[0]:           "funnel-simple",
	&icons.ContentLink[0]:                 "link",
	&icons.ContentRemove[0]:               "minus",
	&icons.ContentSend[0]:                 "paper-plane-right",
	&icons.ContentSort[0]:                 "sort-ascending",
	&icons.ContentUndo[0]:                 "arrow-counter-clockwise",
	&icons.DeviceDataUsage[0]:             "chart-donut",
	&icons.DeviceGPSFixed[0]:              "crosshair",
	&icons.DeviceStorage[0]:               "hard-drive",
	&icons.EditorBorderColor[0]:           "note-pencil",
	&icons.EditorInsertDriveFile[0]:       "file",
	&icons.EditorModeEdit[0]:              "pencil-simple",
	&icons.EditorWrapText[0]:              "arrow-u-down-left",
	&icons.FileFolder[0]:                  "folder",
	&icons.FileFolderShared[0]:            "folders",
	&icons.HardwareComputer[0]:            "desktop",
	&icons.HardwareDeveloperBoard[0]:      "circuitry",
	&icons.HardwareHeadset[0]:             "headphones",
	&icons.HardwareKeyboard[0]:            "keyboard",
	&icons.HardwareLaptopMac[0]:           "laptop",
	&icons.HardwareMemory[0]:              "cpu",
	&icons.ImageCameraAlt[0]:              "camera",
	&icons.ImageFilterNone[0]:             "stack-simple",
	&icons.ImageFlare[0]:                  "sparkle",
	&icons.ImageFlashOn[0]:                "lightning",
	&icons.ImageImage[0]:                  "image",
	&icons.MapsLayers[0]:                  "stack",
	&icons.MapsPlace[0]:                   "map-pin",
	&icons.NavigationApps[0]:              "dots-nine",
	&icons.NavigationArrowBack[0]:         "arrow-left",
	&icons.NavigationArrowDownward[0]:     "arrow-down",
	&icons.NavigationArrowForward[0]:      "arrow-right",
	&icons.NavigationArrowUpward[0]:       "arrow-up",
	&icons.NavigationCheck[0]:             "check",
	&icons.NavigationChevronLeft[0]:       "caret-left",
	&icons.NavigationChevronRight[0]:      "caret-right",
	&icons.NavigationClose[0]:             "x",
	&icons.NavigationExpandMore[0]:        "caret-down",
	&icons.NavigationMoreHoriz[0]:         "dots-three",
	&icons.NavigationRefresh[0]:           "arrow-clockwise",
	&icons.NavigationUnfoldLess[0]:        "arrows-in-line-vertical",
	&icons.NavigationUnfoldMore[0]:        "arrows-out-line-vertical",
	&icons.NotificationPower[0]:           "plug",
	&icons.SocialNotificationsNone[0]:     "bell",
	&icons.SocialNotificationsPaused[0]:   "bell-z",
	&icons.SocialPerson[0]:                "user",
	&icons.SocialPublic[0]:                "globe",
	&icons.ToggleCheckBox[0]:              "check-square",
	&icons.ToggleCheckBoxOutlineBlank[0]:  "square",
	&icons.ToggleIndeterminateCheckBox[0]: "minus-square",
	&icons.ToggleRadioButtonChecked[0]:    "radio-button",
	&icons.ToggleRadioButtonUnchecked[0]:  "circle",
}

func surfaceList() int {
	return kit.SurfaceMenu
}

var bentoIcon = sync.OnceValue(func() paint.ImageOp {
	src, err := png.Decode(bytes.NewReader(appicon.PNG()))
	if err != nil {
		return paint.ImageOp{}
	}
	b := src.Bounds()
	x0, y0, side := b.Min.X+b.Dx()*100/1024, b.Min.Y+b.Dy()*100/1024, b.Dx()*824/1024
	const out = 206
	dst := image.NewNRGBA(image.Rect(0, 0, out, out))
	step := side / out
	for y := range out {
		for x := range out {
			var r, g, bl, a, n uint32
			for dy := range step {
				for dx := range step {
					cr, cg, cb, ca := src.At(x0+x*step+dx, y0+y*step+dy).RGBA()
					r, g, bl, a, n = r+cr, g+cg, bl+cb, a+ca, n+1
				}
			}
			if a == 0 {
				continue
			}
			dst.SetNRGBA(x, y, color.NRGBA{R: uint8(r * 255 / a), G: uint8(g * 255 / a), B: uint8(bl * 255 / a), A: uint8(a / n >> 8)})
		}
	}
	return paint.NewImageOp(dst)
})

func drawBentoIcon(gtx layout.Context, side int) bool {
	ic := bentoIcon()
	sz := ic.Size()
	if sz.X == 0 {
		return false
	}
	sc := float32(side) / float32(sz.X)
	t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
	ic.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	t.Pop()
	return true
}
