package x11

import (
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/xerrors"
	"github.com/golang-gui/goui/platform/linux/libs/xfixes"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
)

const (
	clipboardReadTimeout = 5 * time.Second
	clipboardChunkSize   = 64 << 10
	clipboardTargetLimit = 4096
	clipboardSendLimit   = 128
)

type clipboard struct {
	offer      map[xlib.Atom][]byte
	targets    []xlib.Atom
	pending    *clipboardRead
	sends      map[selectionProperty]*clipboardSend
	sendBytes  int
	ownerEvent xlib.EventType
	closed     bool
}

type selectionProperty struct {
	window   xlib.Window
	property xlib.Atom
}

type clipboardSend struct {
	target   xlib.Atom
	data     []byte
	offset   int
	deadline time.Time
	peerGone bool
}

type clipboardTarget struct {
	format string
	atom   xlib.Atom
}

type clipboardRead struct {
	callback   func(common.ClipboardData, error)
	requestor  xlib.Window
	owner      xlib.Window
	deadline   time.Time
	target     xlib.Atom
	advertised bool
	candidates []clipboardTarget
	streams    map[xlib.Atom]*clipboardStream
	result     common.ClipboardData
	remaining  int
}

type clipboardStream struct {
	target clipboardTarget
	data   []byte
}

func newClipboard() *clipboard {
	return &clipboard{}
}

func clipboardTargets(format string, create bool) []xlib.Atom {
	switch format {
	case common.ClipboardText:
		return []xlib.Atom{platform.atoms.UTF8_STRING, platform.atoms.clipboardPlainUTF8, platform.atoms.clipboardPlain, xlib.AtomString}
	case common.ClipboardHTML:
		return []xlib.Atom{platform.atoms.clipboardHTML, platform.atoms.clipboardHTMLUTF8}
	default:
		atom := platform.display.InternAtom(format, !create)
		if atom != 0 {
			return []xlib.Atom{atom}
		}
		return nil
	}
}

func (c *clipboard) SetText(text string) error {
	var data common.ClipboardData
	data.SetText(text)
	return c.SetData(data)
}

func (c *clipboard) SetData(data common.ClipboardData) error {
	if c.closed {
		return common.ErrUnavailable
	}
	if err := data.Validate(); err != nil {
		return err
	}
	wire := make(map[xlib.Atom][]byte)
	targets := []xlib.Atom{platform.atoms.TARGETS, platform.atoms.clipboardMultiple}
	for _, format := range data.Formats() {
		value, _ := data.Bytes(format)
		for _, target := range clipboardTargets(format, true) {
			encoded := value
			if target == xlib.AtomString {
				var ok bool
				if encoded, ok = clipboardLatin1(string(value)); !ok {
					continue
				}
			}
			wire[target] = encoded
			targets = append(targets, target)
		}
	}
	d := platform.display
	d.SetSelectionOwner(platform.atoms.CLIPBOARD, platform.helper, 0)
	if d.GetSelectionOwner(platform.atoms.CLIPBOARD) != platform.helper {
		c.offer, c.targets = nil, nil
		return errors.New("clipboard: could not acquire selection ownership")
	}
	c.offer, c.targets = wire, targets
	return nil
}

func (c *clipboard) RequestText(callback func(string, error)) {
	c.RequestData([]string{common.ClipboardText}, func(data common.ClipboardData, err error) {
		text, _ := data.Text()
		callback(text, err)
	})
}

func (c *clipboard) RequestData(formats []string, callback func(common.ClipboardData, error)) {
	var empty common.ClipboardData
	if c.closed || platform.eventLoop == nil || platform.eventLoop.state.Quitting() {
		callback(empty, common.ErrUnavailable)
		return
	}
	if c.pending != nil {
		callback(empty, errors.New("clipboard: another read is pending"))
		return
	}
	formats, err := common.ClipboardFormats(formats)
	if err != nil {
		callback(empty, err)
		return
	}
	d := platform.display
	owner := d.GetSelectionOwner(platform.atoms.CLIPBOARD)
	if owner == 0 {
		callback(empty, nil)
		return
	}
	if owner == platform.helper && c.offer != nil {
		var result common.ClipboardData
		for _, format := range formats {
			targets := clipboardTargets(format, false)
			if len(targets) != 0 {
				if value, ok := c.offer[targets[0]]; ok {
					result.SetBytes(format, value)
				}
			}
		}
		callback(result, nil)
		return
	}

	// Each read has a fresh requestor, isolating old replies and its XFixes
	// subscription. Destroying it also releases the subscription.
	w := d.CreateWindow(platform.defScreen.Root, 0, 0, 1, 1, 0,
		int(platform.defScreen.RootDepth), xlib.WindowClassInputOutput, platform.defScreen.RootVisual, 0, nil)
	if w == 0 {
		callback(empty, common.ErrUnavailable)
		return
	}
	d.SelectInput(w, xlib.EventMaskPropertyChange)
	if c.ownerEvent != 0 {
		xfixes.SelectSelectionInput(d, w, platform.atoms.CLIPBOARD,
			xfixes.SetSelectionOwnerNotifyMask|xfixes.SelectionWindowDestroyNotifyMask|xfixes.SelectionClientCloseNotifyMask)
	}
	c.pending = &clipboardRead{callback: callback, requestor: w, owner: owner,
		deadline: time.Now().Add(clipboardReadTimeout), remaining: common.MaxClipboardDataBytes}
	for _, format := range formats {
		for _, atom := range clipboardTargets(format, false) {
			c.pending.candidates = append(c.pending.candidates, clipboardTarget{format, atom})
		}
	}
	if d.GetSelectionOwner(platform.atoms.CLIPBOARD) != owner {
		c.finish(common.ClipboardData{}, common.ErrClipboardChanged)
		return
	}
	c.convert(platform.atoms.TARGETS)
}

func (c *clipboard) convert(target xlib.Atom) {
	c.pending.target = target
	platform.display.ConvertSelection(platform.atoms.CLIPBOARD, target, platform.atoms.GOUI_CLIPBOARD, c.pending.requestor, 0)
	platform.display.Flush()
}

func (c *clipboard) finish(result common.ClipboardData, err error) {
	r := c.pending
	if r == nil {
		return
	}
	c.pending = nil
	if r.requestor != 0 {
		platform.display.DestroyWindow(r.requestor)
		platform.display.Flush()
	}
	r.callback(result, err)
}

func (c *clipboard) complete() {
	r := c.pending
	if platform.display.GetSelectionOwner(platform.atoms.CLIPBOARD) != r.owner {
		c.finish(common.ClipboardData{}, common.ErrClipboardChanged)
		return
	}
	if len(r.result.Formats()) > 0 {
		if err := r.result.Validate(); err != nil {
			c.finish(common.ClipboardData{}, err)
			return
		}
	}
	c.finish(r.result, nil)
}

func (c *clipboard) expire(now time.Time) {
	for key, send := range c.sends {
		if send.peerGone || !now.Before(send.deadline) {
			c.removeSend(key)
		}
	}
	if c.pending != nil && !now.Before(c.pending.deadline) {
		c.finish(common.ClipboardData{}, common.ErrClipboardTimeout)
	}
}

func (c *clipboard) pollTimeout(now time.Time) int {
	var deadline time.Time
	if c.pending != nil {
		deadline = c.pending.deadline
	}
	for _, send := range c.sends {
		if deadline.IsZero() || send.deadline.Before(deadline) {
			deadline = send.deadline
		}
	}
	if deadline.IsZero() {
		return -1
	}
	return int((max(0, deadline.Sub(now)) + time.Millisecond - 1) / time.Millisecond)
}

func (c *clipboard) close() {
	c.closed = true
	for key := range c.sends {
		c.removeSend(key)
	}
	c.offer, c.targets = nil, nil
	c.finish(common.ClipboardData{}, common.ErrUnavailable)
}

func (c *clipboard) handleSelectionClear(ev *xlib.SelectionClearEvent) {
	// A queued clear from an older offer can arrive after we reacquire it.
	if ev.Selection == platform.atoms.CLIPBOARD &&
		platform.display.GetSelectionOwner(ev.Selection) != platform.helper {
		c.offer, c.targets = nil, nil
	}
}

func (c *clipboard) handleSelectionRequest(ev *xlib.SelectionRequestEvent) {
	if ev.Selection != platform.atoms.CLIPBOARD {
		return
	}
	d := platform.display
	property := ev.Property
	if property == 0 && ev.Target != platform.atoms.clipboardMultiple {
		property = ev.Target // obsolete requestor
	}
	var missing bool
	trap := xerrors.Begin(d, []xlib.ID{xlib.ID(ev.Requestor)}, &missing, xlib.BadWindow)
	if c.offer == nil || property == 0 {
		property = 0
	} else if ev.Target == platform.atoms.clipboardMultiple {
		pairs, err := clipboardAtoms(ev.Requestor, property, platform.atoms.clipboardAtomPair, 2*clipboardTargetLimit, false)
		if err != nil || len(pairs)%2 != 0 {
			property = 0
		} else {
			properties := map[xlib.Atom]bool{property: true}
			for i := 0; i < len(pairs); i += 2 {
				target, prop := pairs[i], pairs[i+1]
				if prop == 0 || properties[prop] || !c.offerTarget(ev.Requestor, target, prop) {
					pairs[i+1] = 0
				} else {
					properties[prop] = true
				}
			}
			d.ChangeProperty(ev.Requestor, property, platform.atoms.clipboardAtomPair, 32, xlib.PropModeReplace, cgo.CSlice(pairs), len(pairs))
		}
	} else if !c.offerTarget(ev.Requestor, ev.Target, property) {
		property = 0
	}
	var reply xlib.Event
	sel := reply.SelectionEvent()
	sel.Type, sel.Requestor, sel.Selection, sel.Target, sel.Property, sel.Time =
		xlib.SelectionNotify, ev.Requestor, ev.Selection, ev.Target, property, ev.Time
	d.SendEvent(ev.Requestor, false, 0, &reply)
	trap.End()
	d.Flush()
}

func (c *clipboard) offerTarget(w xlib.Window, target, property xlib.Atom) bool {
	d := platform.display
	key := selectionProperty{w, property}
	if c.sends[key] != nil {
		return false
	}
	if target == platform.atoms.TARGETS {
		d.ChangeProperty(w, property, xlib.AtomAtom, 32, xlib.PropModeReplace, cgo.CSlice(c.targets), len(c.targets))
		return true
	}
	value, ok := c.offer[target]
	if !ok {
		return false
	}
	if len(value) <= clipboardChunkSize {
		d.ChangeProperty(w, property, target, 8, xlib.PropModeReplace, cgo.CSlice(value), len(value))
		return true
	}
	if len(c.sends) >= clipboardSendLimit || len(value) > common.MaxClipboardDataBytes-c.sendBytes ||
		!platform.watchSelectionProperty(w) {
		return false
	}
	if c.sends == nil {
		c.sends = make(map[selectionProperty]*clipboardSend)
	}
	send := &clipboardSend{target: target, data: value, deadline: time.Now().Add(clipboardReadTimeout)}
	c.sends[key] = send
	c.sendBytes += len(value)
	size := []xlib.Atom{xlib.Atom(len(value))}
	d.ChangeProperty(w, property, platform.atoms.INCR, 32, xlib.PropModeReplace, cgo.CSlice(size), 1)
	return true
}

func (c *clipboard) removeSend(key selectionProperty) {
	c.sendBytes -= len(c.sends[key].data)
	delete(c.sends, key)
	platform.unwatchSelectionProperty(key.window)
}

func (c *clipboard) handleProperty(ev *xlib.PropertyEvent) bool {
	key := selectionProperty{ev.Window, ev.Atom}
	if send := c.sends[key]; send != nil && ev.State == 1 { // PropertyDelete acknowledges a chunk.
		value := send.data[send.offset:min(len(send.data), send.offset+clipboardChunkSize)]
		d := platform.display
		trap := xerrors.Begin(d, []xlib.ID{xlib.ID(ev.Window)}, &send.peerGone, xlib.BadWindow)
		d.ChangeProperty(ev.Window, ev.Atom, send.target, 8, xlib.PropModeReplace, cgo.CSlice(value), len(value))
		trap.End()
		if len(value) == 0 {
			c.removeSend(key)
		} else {
			send.offset += len(value)
		}
		d.Flush()
		return true
	}

	r := c.pending
	if r == nil || r.requestor != ev.Window || ev.State != 0 || r.streams[ev.Atom] == nil {
		return false
	}
	stream := r.streams[ev.Atom]
	value, incremental, err := readClipboardProperty(r.requestor, ev.Atom, stream.target.atom, r.remaining)
	if err != nil || incremental {
		if err == nil {
			err = errors.New("clipboard: nested INCR property")
		}
		c.finish(common.ClipboardData{}, err)
		return true
	}
	if len(value) != 0 {
		stream.data = append(stream.data, value...)
		r.remaining -= len(value)
		platform.display.Flush()
		return true
	}
	delete(r.streams, ev.Atom)
	if err := r.store(stream.target, stream.data); err != nil {
		c.finish(common.ClipboardData{}, err)
	} else if len(r.streams) == 0 {
		c.readNext()
	}
	return true
}

func (c *clipboard) handleSelectionNotify(ev *xlib.SelectionEvent) {
	r := c.pending
	if r == nil || ev.Requestor != r.requestor || ev.Selection != platform.atoms.CLIPBOARD || ev.Target != r.target {
		return
	}
	if ev.Property != 0 && ev.Property != platform.atoms.GOUI_CLIPBOARD {
		return
	}
	switch r.target {
	case platform.atoms.TARGETS:
		c.readTargets(ev.Property)
	case platform.atoms.clipboardMultiple:
		c.readMultiple(ev.Property)
	default:
		target := r.candidates[0]
		r.candidates = r.candidates[1:]
		if ev.Property != 0 {
			if err := r.read(ev.Property, target); err != nil {
				c.finish(common.ClipboardData{}, err)
				return
			}
		} else if r.advertised {
			c.finish(common.ClipboardData{}, fmt.Errorf("clipboard: advertised conversion refused for %s", target.format))
			return
		}
		c.readNext()
	}
}

func (c *clipboard) readTargets(property xlib.Atom) {
	r := c.pending
	if property == 0 { // old owners can answer data directly without listing formats
		c.readNext()
		return
	}
	atoms, err := clipboardAtoms(r.requestor, property, xlib.AtomAtom, clipboardTargetLimit, true)
	if err != nil {
		c.finish(common.ClipboardData{}, err)
		return
	}
	r.advertised = true
	selected := make(map[string]bool)
	r.candidates = slices.DeleteFunc(r.candidates, func(target clipboardTarget) bool {
		if selected[target.format] || !slices.Contains(atoms, target.atom) {
			return true
		}
		selected[target.format] = true
		return false
	})
	if len(r.candidates) < 2 || !slices.Contains(atoms, platform.atoms.clipboardMultiple) {
		c.readNext()
		return
	}
	// Each target's atom also serves as its distinct property on this private
	// requestor. The MULTIPLE request itself uses GOUI_CLIPBOARD.
	pairs := make([]xlib.Atom, 0, 2*len(r.candidates))
	for _, target := range r.candidates {
		pairs = append(pairs, target.atom, target.atom)
	}
	platform.display.ChangeProperty(r.requestor, property, platform.atoms.clipboardAtomPair, 32,
		xlib.PropModeReplace, cgo.CSlice(pairs), len(pairs))
	c.convert(platform.atoms.clipboardMultiple)
}

func (c *clipboard) readMultiple(property xlib.Atom) {
	r := c.pending
	if property == 0 {
		c.readNext()
		return
	}
	pairs, err := clipboardAtoms(r.requestor, property, platform.atoms.clipboardAtomPair, 2*len(r.candidates), true)
	if err == nil && len(pairs) != 2*len(r.candidates) {
		err = errors.New("clipboard: wrong MULTIPLE response length")
	}
	if err != nil {
		c.finish(common.ClipboardData{}, err)
		return
	}
	for i, target := range r.candidates {
		if pairs[2*i] != target.atom || pairs[2*i+1] != target.atom {
			c.finish(common.ClipboardData{}, fmt.Errorf("clipboard: MULTIPLE conversion failed for %s", target.format))
			return
		}
		if err := r.read(target.atom, target); err != nil {
			c.finish(common.ClipboardData{}, err)
			return
		}
	}
	r.candidates = nil
	c.readNext()
}

func (c *clipboard) readNext() {
	r := c.pending
	if len(r.streams) > 0 {
		platform.display.Flush()
		return
	}
	// Without ownership notifications, multiple independent conversions cannot
	// prove a common offer. MULTIPLE is safe because it is one owner request.
	if c.ownerEvent == 0 && len(r.result.Formats()) > 0 {
		c.complete()
		return
	}
	for len(r.candidates) > 0 {
		target := r.candidates[0]
		if !slices.Contains(r.result.Formats(), target.format) {
			c.convert(target.atom)
			return
		}
		r.candidates = r.candidates[1:]
	}
	c.complete()
}

func (r *clipboardRead) read(property xlib.Atom, target clipboardTarget) error {
	value, incremental, err := readClipboardProperty(r.requestor, property, target.atom, r.remaining)
	if err != nil {
		return err
	}
	if incremental {
		if r.streams == nil {
			r.streams = make(map[xlib.Atom]*clipboardStream)
		}
		r.streams[property] = &clipboardStream{target: target}
		return nil
	}
	r.remaining -= len(value)
	return r.store(target, value)
}

func (r *clipboardRead) store(target clipboardTarget, value []byte) error {
	if target.atom == xlib.AtomString {
		extra := 0
		for _, ch := range value {
			if ch >= utf8.RuneSelf {
				extra++
			}
		}
		if extra > r.remaining {
			return errors.New("clipboard: decoded text exceeds size limit")
		}
		r.remaining -= extra
		decoded := make([]byte, 0, len(value)+extra)
		for _, ch := range value {
			decoded = utf8.AppendRune(decoded, rune(ch))
		}
		value = decoded
	}
	if (target.format == common.ClipboardText || target.format == common.ClipboardHTML) && !utf8.Valid(value) {
		return fmt.Errorf("clipboard: invalid UTF-8 in %s", target.format)
	}
	r.result.SetBytes(target.format, value)
	return nil
}

func readClipboardProperty(w xlib.Window, property, target xlib.Atom, limit int) ([]byte, bool, error) {
	var typ xlib.Atom
	var format int32
	var count, remaining uint
	var data *byte
	length := max(1, (limit+3)/4)
	status := platform.display.GetWindowProperty(w, property, 0, length, true, xlib.AtomAny,
		&typ, &format, &count, &remaining, &data)
	if data != nil {
		defer xlib.Free(data)
	}
	if status != 0 || remaining != 0 || (count != 0 && data == nil) {
		return nil, false, errors.New("clipboard: incomplete or oversized property")
	}
	if typ == platform.atoms.INCR && format == 32 && count == 1 {
		if uint(*(*xlib.Atom)(unsafe.Pointer(data))) > uint(limit) {
			return nil, false, errors.New("clipboard: INCR exceeds size limit")
		}
		return nil, true, nil
	}
	if typ != target || format != 8 || count > uint(limit) {
		return nil, false, errors.New("clipboard: unexpected property type, size or format")
	}
	return slices.Clone(unsafe.Slice(data, count)), false, nil
}

func clipboardAtoms(w xlib.Window, property, expected xlib.Atom, limit int, delete bool) ([]xlib.Atom, error) {
	var typ xlib.Atom
	var format int32
	var count, remaining uint
	var data *byte
	status := platform.display.GetWindowProperty(w, property, 0, limit, delete, xlib.AtomAny,
		&typ, &format, &count, &remaining, &data)
	if data != nil {
		defer xlib.Free(data)
	}
	if status != 0 || typ != expected || format != 32 || remaining != 0 || count > uint(limit) || (count != 0 && data == nil) {
		return nil, errors.New("clipboard: invalid atom list property")
	}
	return slices.Clone(unsafe.Slice((*xlib.Atom)(unsafe.Pointer(data)), count)), nil
}

func clipboardLatin1(text string) ([]byte, bool) {
	result := make([]byte, 0, len(text))
	for _, r := range text {
		if r > 0xff {
			return nil, false
		}
		result = append(result, byte(r))
	}
	return result, true
}

// The event mask belongs to the X connection, so clipboard and XDND transfers
// to the same requestor must share a watch and restore its existing mask.
type selectionWatch struct {
	mask uint
	refs int
}

func (p *Platform) watchSelectionProperty(w xlib.Window) bool {
	if watch, ok := p.selectionWatches[w]; ok {
		watch.refs++
		p.selectionWatches[w] = watch
		return true
	}
	var attr xlib.WindowAttributes
	var missing bool
	trap := xerrors.Begin(p.display, []xlib.ID{xlib.ID(w)}, &missing, xlib.BadWindow)
	defer trap.End()
	if p.display.GetWindowAttributes(w, &attr) == 0 {
		return false
	}
	mask := uint(attr.YourEventMask)
	p.display.SelectInput(w, mask|xlib.EventMaskPropertyChange|xlib.EventMaskStructureNotify)
	if p.selectionWatches == nil {
		p.selectionWatches = make(map[xlib.Window]selectionWatch)
	}
	p.selectionWatches[w] = selectionWatch{mask: mask, refs: 1}
	return true
}

func (p *Platform) unwatchSelectionProperty(w xlib.Window) {
	watch, ok := p.selectionWatches[w]
	if !ok {
		return
	}
	if watch.refs > 1 {
		watch.refs--
		p.selectionWatches[w] = watch
		return
	}
	delete(p.selectionWatches, w)
	var missing bool
	trap := xerrors.Begin(p.display, []xlib.ID{xlib.ID(w)}, &missing, xlib.BadWindow)
	p.display.SelectInput(w, watch.mask)
	trap.End()
}

func (p *Platform) clipboardPeerDestroyed(w xlib.Window) {
	delete(p.selectionWatches, w)
	if p.clipboard != nil {
		for key := range p.clipboard.sends {
			if key.window == w {
				p.clipboard.removeSend(key)
			}
		}
	}
}
