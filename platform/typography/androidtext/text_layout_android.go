package androidtext

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
	"unsafe"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/android/libs/bitmap"
	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/lifecycle"
	"github.com/golang-gui/goui/platform/typography/utils"
)

type TextLayout struct {
	native                        layoutPeer
	fonts                         *fontCollection
	global                        string
	raster                        textRaster
	text                          string
	format                        typography.TextFormat
	width, height                 float32
	positions                     utils.StringPosition
	life                          lifecycle.Layout
	sizeValid, metricsValid       bool
	measuredWidth, measuredHeight float32
	lines                         []typography.TextLine
	clusters                      []typography.TextCluster
}

func (t *TextLayout) Destroy() {
	if !t.life.BeginDestroy() {
		return
	}
	e := frame()
	defer e.PopLocalFrame(0)
	err := t.native.close(e)
	if rasterErr := t.raster.destroy(e); err == nil {
		err = rasterErr
	}
	e.DeleteGlobalRef(jni.Object(t.native))
	t.native = 0
	t.fonts.release(e)
	t.fonts = nil
	t.lines = nil
	t.clusters = nil
	diagnostic.Record(diagnostic.LayoutDestroy, 1)
	if err != nil {
		panic(err)
	}
}
func (t *TextLayout) Text() string                           { return t.text }
func (t *TextLayout) Format() typography.TextFormat          { return t.format }
func (t *TextLayout) Size() (float32, float32)               { return t.width, t.height }
func (t *TextLayout) ConnectChanged(fn func()) signal.Handle { return t.life.ConnectChanged(fn) }
func (t *TextLayout) ConnectDestroy(fn func()) signal.Handle { return t.life.ConnectDestroy(fn) }
func (t *TextLayout) changed(metrics bool) {
	if metrics {
		t.sizeValid, t.metricsValid = false, false
		t.lines = nil
		t.clusters = nil
	}
	t.life.Changed()
}
func (t *TextLayout) SetSize(width, height float32) {
	if t.width == width && t.height == height {
		return
	}
	if err := dimensions(width, height); err != nil {
		panic(err)
	}
	e := frame()
	defer e.PopLocalFrame(0)
	if err := t.native.setSize(e, width, height); err != nil {
		panic(err)
	}
	t.width = width
	t.height = height
	diagnostic.Record(diagnostic.LayoutResize, 1)
	t.changed(true)
}
func (t *TextLayout) SetTextAlignment(value typography.TextAlignment) {
	if t.format.TextAlign == value {
		return
	}
	if err := alignment(value); err != nil {
		panic(err)
	}
	e := frame()
	defer e.PopLocalFrame(0)
	if err := t.native.setAlignment(e, int32(value)); err != nil {
		panic(err)
	}
	t.format.TextAlign = value
	t.changed(true)
}
func (t *TextLayout) SetWrapMode(value typography.WrapMode) {
	if t.format.WrapMode == value {
		return
	}
	if err := wrapping(value); err != nil {
		panic(err)
	}
	e := frame()
	defer e.PopLocalFrame(0)
	if err := t.native.setWrap(e, int32(value)); err != nil {
		panic(err)
	}
	t.format.WrapMode = value
	t.changed(true)
}
func (t *TextLayout) SetTabWidth(value float32) {
	if t.format.TabWidth == value {
		return
	}
	if err := utils.ValidateTabWidth(value); err != nil {
		panic(err)
	}
	e := frame()
	defer e.PopLocalFrame(0)
	if err := t.native.setTabWidth(e, value); err != nil {
		panic(err)
	}
	t.format.TabWidth = value
	t.changed(true)
}
func (t *TextLayout) textRange(start, length int) (int32, int32) {
	utils.CheckTextRange(t.text, start, length)
	return int32(t.positions.ToUtf16(start)), int32(t.positions.ToUtf16(start + length))
}
func (t *TextLayout) SetTextFont(start, length int, font typography.FontInfo) {
	a, b := t.textRange(start, length)
	font, err := resolveFont(font)
	if err != nil {
		panic(err)
	}
	e := frame()
	defer e.PopLocalFrame(0)
	face, err := t.fonts.resolve(e, font, t.global)
	if err != nil {
		panic(err)
	}
	if err = t.native.setFont(e, a, b, face, font.Size*96/72*nativeUnits); err != nil {
		panic(err)
	}
	t.changed(true)
}
func (t *TextLayout) SetTextColor(start, length int, c color.Color) {
	a, b := t.textRange(start, length)
	e := frame()
	defer e.PopLocalFrame(0)
	if err := t.native.setColor(e, a, b, argb(c)); err != nil {
		panic(err)
	}
	t.changed(false)
}
func (t *TextLayout) SetUnderline(start, length int, enabled bool) {
	a, b := t.textRange(start, length)
	e := frame()
	defer e.PopLocalFrame(0)
	if err := t.native.setUnderline(e, a, b, enabled); err != nil {
		panic(err)
	}
	t.changed(false)
}
func (t *TextLayout) SetStrikethrough(start, length int, enabled bool) {
	a, b := t.textRange(start, length)
	e := frame()
	defer e.PopLocalFrame(0)
	if err := t.native.setStrike(e, a, b, enabled); err != nil {
		panic(err)
	}
	t.changed(false)
}
func (t *TextLayout) SetPlaceholder(start int, metrics *typography.PlaceholderMetrics) {
	utils.CheckPlaceholder(t.text, start, metrics)
	var value typography.PlaceholderMetrics
	var present int32
	if metrics != nil {
		value = *metrics
		if float64(value.Width)*64 > math.MaxInt32 || float64(value.Height)*64 > math.MaxInt32 {
			panic("androidtext: placeholder exceeds native coordinate range")
		}
		present = 1
	}
	e := frame()
	defer e.PopLocalFrame(0)
	if err := t.native.setPlaceholder(e, int32(t.positions.ToUtf16(start)), present, value.Width, value.Height, value.Baseline); err != nil {
		panic(err)
	}
	t.changed(true)
}
func (t *TextLayout) prepareMetrics() {
	if t.metricsValid {
		return
	}
	e := frame()
	defer e.PopLocalFrame(0)
	data, err := t.native.metrics(e)
	if err != nil {
		panic(err)
	}
	li, lf, ci, cf := data.lineIndices, data.lineCoordinates, data.clusterIndices, data.clusterCoordinates
	if len(li)%2 != 0 || len(lf) != len(li)/2*5 || len(ci)%4 != 0 || len(ci) != len(cf) {
		panic("androidtext: invalid metrics packet")
	}
	lines := make([]typography.TextLine, len(li)/2)
	clusters := make([]typography.TextCluster, len(ci)/4)
	for i := range lines {
		a := t.positions.ToUtf8(int(li[i*2]))
		b := t.positions.ToUtf8(int(li[i*2] + li[i*2+1]))
		f := lf[i*5:]
		lines[i] = typography.TextLine{Start: a, Length: b - a, X: f[0] / nativeUnits, Y: f[1] / nativeUnits, Width: f[2] / nativeUnits, Height: f[3] / nativeUnits, Baseline: f[4] / nativeUnits}
	}
	for i := range clusters {
		ints := ci[i*4:]
		f := cf[i*4:]
		a := t.positions.ToUtf8(int(ints[0]))
		b := t.positions.ToUtf8(int(ints[0] + ints[1]))
		line := int(ints[2])
		if a < 0 || b < a || line < 0 || line >= len(lines) {
			panic("androidtext: invalid cluster range")
		}
		clusters[i] = typography.TextCluster{Start: a, Length: b - a, X: f[0] / nativeUnits, Y: f[1] / nativeUnits, Width: f[2] / nativeUnits, Height: f[3] / nativeUnits, LineIndex: line, Direction: typography.TextDirection(ints[3])}
		lines[line].Clusters = append(lines[line].Clusters, clusters[i])
	}
	t.lines = lines
	t.clusters = clusters
	t.metricsValid = true
	if !t.sizeValid {
		var w, h float32
		for _, line := range lines {
			w = max(w, line.Width)
			h = max(h, line.Y+line.Height)
		}
		t.measuredWidth, t.measuredHeight, t.sizeValid = w, h, true
	}
}
func (t *TextLayout) MeasureMetrics() ([]typography.TextLine, []typography.TextCluster) {
	t.prepareMetrics()
	lines, clusters := slices.Clone(t.lines), slices.Clone(t.clusters)
	offset := 0
	for i := range lines {
		count := len(lines[i].Clusters)
		if count > 0 {
			lines[i].Clusters = clusters[offset : offset+count]
		}
		offset += count
	}
	return lines, clusters
}
func (t *TextLayout) MeasureSize() (float32, float32) {
	if !t.sizeValid {
		e := frame()
		defer e.PopLocalFrame(0)
		w, h, err := t.native.measureSize(e)
		if err != nil {
			panic(err)
		}
		t.measuredWidth, t.measuredHeight, t.sizeValid = w, h, true
	}
	return t.measuredWidth, t.measuredHeight
}

var _ typography.TextLayout = (*TextLayout)(nil)

// textRaster owns one reusable software bitmap and Canvas per TextLayout.
// Java batch layout never owns or replaces these drawing resources.
type textRaster struct {
	bitmap        sdk.Bitmap
	canvas        sdk.Canvas
	width, height int
}

func (r *textRaster) destroy(e jni.Env) (err error) {
	if r.canvas != 0 {
		err = r.canvas.SetBitmap(e, 0)
		e.DeleteGlobalRef(jni.Object(r.canvas))
		r.canvas = 0
	}
	if r.bitmap != 0 {
		if recycleErr := r.bitmap.Recycle(e); err == nil {
			err = recycleErr
		}
		e.DeleteGlobalRef(jni.Object(r.bitmap))
		r.bitmap = 0
	}
	r.width, r.height = 0, 0
	return
}
func (r *textRaster) ensure(e jni.Env, w, h int) error {
	if r.bitmap != 0 && r.width >= w && r.height >= h {
		return nil
	}
	config, err := sdk.BitmapARGB8888(e)
	if err != nil {
		return err
	}
	bitmap, err := sdk.CreateBitmap(e, int32(w), int32(h), config)
	if err != nil {
		return err
	}
	if err = bitmap.SetDensity(e, sdk.BitmapDensityNone); err != nil {
		_ = bitmap.Recycle(e)
		return err
	}
	ref, err := retain(e, jni.Object(bitmap))
	if err != nil {
		_ = bitmap.Recycle(e)
		return err
	}
	next := sdk.Bitmap(ref)
	if r.canvas == 0 {
		local, createErr := sdk.NewCanvas(e)
		if createErr == nil {
			var ref jni.Object
			ref, createErr = retain(e, jni.Object(local))
			r.canvas = sdk.Canvas(ref)
		}
		if createErr != nil {
			_ = next.Recycle(e)
			e.DeleteGlobalRef(jni.Object(next))
			return createErr
		}
	}
	if err = r.canvas.SetBitmap(e, next); err != nil {
		// A failed Canvas mutation must not leave a reusable but unknown binding.
		_ = r.destroy(e)
		_ = next.Recycle(e)
		e.DeleteGlobalRef(jni.Object(next))
		return err
	}
	previous := r.bitmap
	r.bitmap, r.width, r.height = next, w, h
	if previous != 0 {
		err = previous.Recycle(e)
		e.DeleteGlobalRef(jni.Object(previous))
	}
	return err
}
func (r *textRaster) draw(e jni.Env, layout layoutPeer, scale float32, region image.Rectangle, w, h int) (result error) {
	if result = r.ensure(e, w, h); result != nil {
		return
	}
	if result = r.bitmap.EraseColor(e, 0); result != nil {
		return
	}
	if _, result = r.canvas.Save(e); result != nil {
		return
	}
	defer func() {
		if err := r.canvas.Restore(e); err != nil {
			if result == nil {
				result = err
			}
			_ = r.destroy(e)
		}
	}()
	if _, result = r.canvas.ClipRect(e, 0, 0, float32(w), float32(h)); result != nil {
		return
	}
	if result = r.canvas.Translate(e, -float32(region.Min.X), -float32(region.Min.Y)); result != nil {
		return
	}
	if result = r.canvas.Scale(e, scale/nativeUnits, scale/nativeUnits); result != nil {
		return
	}
	result = layout.draw(e, r.canvas)
	return
}

func (t *TextLayout) Rasterize(scale float32, region image.Rectangle, buf []byte) (typography.TextBitmap, error) {
	if scale <= 0 || math.IsInf(float64(scale), 0) || math.IsNaN(float64(scale)) {
		return typography.TextBitmap{}, fmt.Errorf("androidtext: invalid raster scale %g", scale)
	}
	w, h, err := utils.RasterDimensions(region)
	if err != nil || w == 0 || h == 0 {
		return typography.TextBitmap{}, err
	}
	for _, v := range []int{region.Min.X, region.Min.Y} {
		if int64(v) < math.MinInt32 || int64(v) > math.MaxInt32 {
			return typography.TextBitmap{}, fmt.Errorf("androidtext: raster origin is outside native integer range")
		}
	}
	e := frame()
	defer e.PopLocalFrame(0)
	if err = t.raster.draw(e, t.native, scale, region, w, h); err != nil {
		return typography.TextBitmap{}, err
	}
	obj := jni.Object(t.raster.bitmap)
	info, status := bitmap.GetInfo(e, obj)
	if err = e.Exception(); err != nil {
		return typography.TextBitmap{}, err
	}
	if status != 0 {
		return typography.TextBitmap{}, fmt.Errorf("androidtext: bitmap info %d", status)
	}
	if info.Format != bitmap.RGBA8888 || info.Flags&3 != 0 || int(info.Width) < w || int(info.Height) < h || uint64(info.Stride) < uint64(w)*4 {
		return typography.TextBitmap{}, fmt.Errorf("androidtext: unexpected bitmap format %+v", info)
	}
	pixels, status := bitmap.LockPixels(e, obj)
	if err = e.Exception(); err != nil {
		return typography.TextBitmap{}, err
	}
	if status != 0 {
		return typography.TextBitmap{}, fmt.Errorf("androidtext: lock bitmap %d", status)
	}
	locked := true
	defer func() {
		if locked {
			bitmap.UnlockPixels(e, obj)
		}
	}()
	if cap(buf) < w*h*4 {
		buf = make([]byte, w*h*4)
	} else {
		buf = buf[:w*h*4]
	}
	for y := 0; y < h; y++ {
		copy(buf[y*w*4:(y+1)*w*4], unsafe.Slice((*byte)(cgo.Pointer(pixels+uintptr(y)*uintptr(info.Stride))), w*4))
	}
	status = bitmap.UnlockPixels(e, obj)
	locked = false
	runtime.KeepAlive(obj)
	if err = e.Exception(); err != nil {
		return typography.TextBitmap{}, err
	}
	if status != 0 {
		return typography.TextBitmap{}, fmt.Errorf("androidtext: unlock bitmap %d", status)
	}
	diagnostic.Record(diagnostic.TextRasterize, 1)
	return typography.TextBitmap{Width: w, Height: h, Stride: w * 4, Pixels: buf}, nil
}
