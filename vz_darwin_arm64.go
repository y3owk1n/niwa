package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// This file is the process that owns one macOS machine. Only the process that starts a
// machine of Apple's Virtualization framework can use its screen, its keyboard, and its
// saved states. So it stays, and takes the commands of QMP that niwa also sends to QEMU.

// AppKit wants the first thread of a program, and main runs on it only after this.
func init() { runtime.LockOSThread() }

type (
	point struct{ X, Y float64 }
	size  struct{ W, H float64 }
	rect  struct {
		At   point
		Size size
	}
)

var (
	mainQueue     uintptr
	dispatchAsync func(queue uintptr, block objc.Block)
	wheelEvent    func(source uintptr, unit, wheels uint32, y, x, z int32) objc.ID
	setEventField func(event uintptr, field uint32, value int64)
)

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func send(to objc.ID, name string, args ...any) objc.ID {
	return to.Send(objc.RegisterName(name), args...)
}

func get[T any](from objc.ID, name string, args ...any) T {
	return objc.Send[T](from, objc.RegisterName(name), args...)
}

// create makes an object that goes away after this turn of the main thread, unless something
// else keeps it. One that stays too long can keep the disk of before a reset open.
func create(name string) objc.ID { return with(name, "init") }

func with(name, start string, args ...any) objc.ID {
	return send(send(send(class(name), "alloc"), start, args...), "autorelease")
}

func text(s string) objc.ID { return send(class("NSString"), "stringWithUTF8String:", s+"\x00") }

func fileURL(path string) objc.ID { return send(class("NSURL"), "fileURLWithPath:", text(path)) }

func list(items ...objc.ID) objc.ID {
	all := send(class("NSMutableArray"), "array")
	for _, i := range items {
		send(all, "addObject:", i)
	}
	return all
}

func goText(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return get[string](s, "UTF8String")
}

// failed is what an NSError says, or nil.
func failed(what string, e objc.ID) error {
	if e == 0 {
		return nil
	}
	why := goText(send(e, "localizedDescription"))
	if more := goText(send(e, "localizedFailureReason")); more != "" && more != why {
		why += " " + more
	}
	return fmt.Errorf("%s: %s (%s %d)", what, why, goText(send(e, "domain")), get[int](e, "code"))
}

// loadFrameworks makes the classes known.
func loadFrameworks() error {
	for _, name := range []string{"AppKit", "IOSurface", "Virtualization"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return err
		}
	}
	purego.RegisterLibFunc(&wheelEvent, purego.RTLD_DEFAULT, "CGEventCreateScrollWheelEvent2")
	purego.RegisterLibFunc(&setEventField, purego.RTLD_DEFAULT, "CGEventSetIntegerValueField")
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW)
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&dispatchAsync, lib, "dispatch_async")
	mainQueue, err = purego.Dlsym(lib, "_dispatch_main_q")
	return err
}

// onMain runs f on the first thread, where everything of this file happens, and waits
// until f or something that it started calls done.
func onMain(f func(done func(error))) error {
	result := make(chan error, 1)
	block := objc.NewBlock(func(objc.Block) {
		f(func(err error) { result <- err })
	})
	defer block.Release()
	dispatchAsync(mainQueue, block)
	return <-result
}

// then makes the block that the framework calls with an error or nil.
func then(what string, done func(error)) objc.Block {
	return objc.NewBlock(func(_ objc.Block, e objc.ID) { done(failed(what, e)) })
}

// A host is the process, and the machine that it owns.
type host struct {
	m       machine
	vm      objc.ID
	window  objc.ID // the speck that keeps the machine drawing
	open    objc.ID // the one of niwa view, if any
	view    objc.ID
	flags   uint     // the modifiers that are down
	held    []string // and all keys
	at      point
	pressed bool
}

func (h *host) file(name string) string { return filepath.Join(h.m.dir(), name) }

// configure describes the machine. A saved state loads only into the same description, so a
// change here needs another macShape.
func (h *host) configure() (config objc.ID, err error) {
	var e objc.ID
	read := func(class_, file string) (objc.ID, error) {
		data := send(class("NSData"), "dataWithContentsOfFile:", text(h.file(file)))
		if data == 0 {
			return 0, fmt.Errorf("cannot read %s", h.file(file))
		}
		if got := with(class_, "initWithDataRepresentation:", data); got != 0 {
			return got, nil
		}
		return 0, fmt.Errorf("the framework does not take %s", h.file(file))
	}
	model, err := read("VZMacHardwareModel", "model")
	if err != nil {
		return 0, err
	}
	id, err := read("VZMacMachineIdentifier", "id")
	if err != nil {
		return 0, err
	}
	address, err := os.ReadFile(h.file("address"))
	if err != nil {
		return 0, err
	}
	platform := create("VZMacPlatformConfiguration")
	send(platform, "setHardwareModel:", model)
	send(platform, "setMachineIdentifier:", id)
	send(platform, "setAuxiliaryStorage:", with("VZMacAuxiliaryStorage", "initWithURL:", fileURL(h.file("aux"))))

	const automatic, never = 0, 3 // its cache, and when it waits for the disk. A reset drops what a crash could break.
	image := with("VZDiskImageStorageDeviceAttachment", "initWithURL:readOnly:cachingMode:synchronizationMode:error:", fileURL(h.file("disk")), false, automatic, never, unsafe.Pointer(&e))
	if err := failed("open its disk", e); err != nil {
		return 0, err
	}
	network := create("VZVirtioNetworkDeviceConfiguration")
	send(network, "setAttachment:", create("VZNATNetworkDeviceAttachment"))
	send(network, "setMACAddress:", with("VZMACAddress", "initWithString:", text(string(address))))
	graphics := create("VZMacGraphicsDeviceConfiguration")
	send(graphics, "setDisplays:", list(monitor(monitorSize(h.m.dir()))))

	config = create("VZVirtualMachineConfiguration")
	send(config, "setPlatform:", platform)
	send(config, "setBootLoader:", create("VZMacOSBootLoader"))
	send(config, "setCPUCount:", uint(4))
	send(config, "setMemorySize:", uint64(macMemory)<<30)
	send(config, "setStorageDevices:", list(with("VZVirtioBlockDeviceConfiguration", "initWithAttachment:", image)))
	send(config, "setNetworkDevices:", list(network))
	send(config, "setGraphicsDevices:", list(graphics))
	send(config, "setKeyboards:", list(create("VZMacKeyboardConfiguration")))
	// With Apple's trackpad, two clicks on one place are a double click, however long
	// apart they are.
	send(config, "setPointingDevices:", list(create("VZUSBScreenCoordinatePointingDeviceConfiguration")))
	send(config, "setSocketDevices:", list(create("VZVirtioSocketDeviceConfiguration")))
	send(config, "setEntropyDevices:", list(create("VZVirtioEntropyDeviceConfiguration")))
	for _, check := range []string{"validateWithError:", "validateSaveRestoreSupportWithError:"} {
		if !get[bool](config, check, unsafe.Pointer(&e)) {
			return 0, failed("this Mac does not take the machine", e)
		}
	}
	return config, nil
}

// fresh makes the machine anew, because one that stopped loads no saved state.
func (h *host) fresh() error {
	config, err := h.configure()
	if err != nil {
		return err
	}
	if h.view != 0 {
		send(h.view, "setVirtualMachine:", objc.ID(0))
	}
	if h.vm != 0 {
		send(h.vm, "release")
	}
	h.vm = send(send(class("VZVirtualMachine"), "alloc"), "initWithConfiguration:", config)
	h.flags, h.held, h.pressed = 0, nil, false
	return nil
}

// look gives the machine a window, which it needs to take input. macOS 27 also draws only
// while the window is on the screen. So it is a speck in a corner, under all other windows.
func (h *host) look() {
	if h.window == 0 {
		const speck, desktopLevel, everywhere = 4, -2147483623 + 1, 1<<0 | 1<<4 | 1<<6 | 1<<8 // on all spaces, also those of full-screen apps, and not in the window menu
		h.window = h.newWindow(size{speck, speck}, 0)
		send(h.window, "setLevel:", desktopLevel)
		send(h.window, "setCollectionBehavior:", uint(everywhere))
		send(h.window, "setIgnoresMouseEvents:", true)
		send(h.window, "setCanHide:", false)
		h.view = send(send(class("VZVirtualMachineView"), "alloc"), "initWithFrame:", rect{Size: size{macWidth, macHeight}})
		h.hide()
	}
	send(h.view, "setVirtualMachine:", h.vm)
}

func (h *host) newWindow(s size, style uint) objc.ID {
	const buffered = 2
	w := send(send(class("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", rect{Size: s}, style, uint(buffered), false)
	send(w, "setReleasedWhenClosed:", false)
	return w
}

// inBackground is for a program that has windows but no icon in the Dock. With the stricter
// "prohibited", macOS takes the speck off the screen when a person closes the other window.
const inBackground = 1

// hide shows the machine only in the speck.
func (h *host) hide() {
	send(h.view, "removeFromSuperview")
	send(h.view, "setFrame:", rect{Size: size{macWidth, macHeight}})
	send(send(h.window, "contentView"), "addSubview:", h.view)
	send(send(class("NSApplication"), "sharedApplication"), "setActivationPolicy:", inBackground)
	send(h.window, "orderFrontRegardless")
}

// boot starts the machine from its disk. The first boot also makes the user, and a boot
// into the recovery system can turn off what protects the system.
func (h *host) boot(how string, done func(error)) {
	if err := h.fresh(); err != nil {
		done(err)
		return
	}
	options := create("VZMacOSVirtualMachineStartOptions")
	switch how {
	case "recovery":
		send(options, "setStartUpFromMacOSRecovery:", true)
	case "first":
		user := create("VZMacGuestProvisioningOptions")
		if user == 0 {
			done(errors.New("macOS machines need macOS 27 on this computer"))
			return
		}
		send(user, "setFullName:", text(macUser))
		send(user, "setUsername:", text(macUser))
		send(user, "setPassword:", text(macPassword))
		send(user, "setLogsInAutomatically:", true)
		send(user, "setEnablesRemoteLogin:", true)
		var e objc.ID
		if !get[bool](options, "setGuestProvisioningOptions:error:", user, unsafe.Pointer(&e)) {
			done(failed("name its user", e))
			return
		}
	}
	send(h.vm, "startWithOptions:completionHandler:", options, then("start", func(err error) {
		if err == nil {
			h.look()
		}
		done(err)
	}))
}

const stopped = 0 // the first state of VZVirtualMachineState

func (h *host) state() int { return get[int](h.vm, "state") }

// load goes back to a saved state. The files of the state stay as they are, and the machine
// gets copies, which take no space on a Mac until it writes.
func (h *host) load(tag string, done func(error)) {
	if h.vm != 0 && h.state() != stopped {
		send(h.view, "setVirtualMachine:", objc.ID(0))
		send(h.vm, "stopWithCompletionHandler:", then("stop", func(err error) {
			if err != nil {
				done(err)
				return
			}
			h.load(tag, done)
		}))
		return
	}
	if err := errors.Join(copyState(h.m.savedState(tag), h.m.dir()), h.fresh()); err != nil {
		done(err)
		return
	}
	send(h.vm, "restoreMachineStateFromURL:completionHandler:", fileURL(filepath.Join(h.m.savedState(tag), "memory")), then(notRestored, func(err error) {
		if err != nil {
			done(err)
			return
		}
		h.look()
		send(h.vm, "resumeWithCompletionHandler:", then("go on", done))
	}))
}

// save keeps the machine, and leaves it paused.
func (h *host) save(tag string, done func(error)) {
	dir := h.m.savedState(tag)
	if err := errors.Join(os.RemoveAll(dir), os.MkdirAll(dir, 0o755)); err != nil {
		done(err)
		return
	}
	done = func(done func(error)) func(error) {
		return func(err error) {
			if err != nil {
				_ = os.RemoveAll(dir)
			}
			done(err)
		}
	}(done)
	send(h.vm, "pauseWithCompletionHandler:", then("pause", func(err error) {
		if err != nil {
			done(err)
			return
		}
		send(h.vm, "saveMachineStateToURL:completionHandler:", fileURL(filepath.Join(dir, "memory")), then("save", func(err error) {
			if err == nil {
				err = copyState(h.m.dir(), dir)
			}
			done(err)
		}))
	}))
}

// surface finds the picture that the view shows. The framework has a function for a
// screenshot too, but it is private and crashes the machine.
func (h *host) surface() objc.ID {
	kind := class("IOSurface")
	var inLayer, inView func(objc.ID) objc.ID
	each := func(all objc.ID, find func(objc.ID) objc.ID) objc.ID {
		for i := range get[uint](all, "count") {
			if got := find(send(all, "objectAtIndex:", i)); got != 0 {
				return got
			}
		}
		return 0
	}
	inLayer = func(layer objc.ID) objc.ID {
		if c := send(layer, "contents"); c != 0 && get[bool](c, "isKindOfClass:", kind) {
			return c
		}
		return each(send(layer, "sublayers"), inLayer)
	}
	inView = func(view objc.ID) objc.ID {
		if got := inLayer(send(view, "layer")); got != 0 {
			return got
		}
		return each(send(view, "subviews"), inView)
	}
	return inView(h.view)
}

const bgra = 'B'<<24 | 'G'<<16 | 'R'<<8 | 'A'

func (h *host) picture() (p picture, err error) {
	s := h.surface()
	if s == 0 {
		return p, errNoPicture
	}
	if f := get[uint32](s, "pixelFormat"); f != bgra {
		return p, fmt.Errorf("its picture has the format %#x, which niwa does not know", f)
	}
	const readOnly = 1
	send(s, "lockWithOptions:seed:", uint32(readOnly), unsafe.Pointer(nil))
	defer send(s, "unlockWithOptions:seed:", uint32(readOnly), unsafe.Pointer(nil))
	p.w, p.h = get[int](s, "width"), get[int](s, "height")
	row := get[int](s, "bytesPerRow")
	from := unsafe.Slice(get[*byte](s, "baseAddress"), row*p.h)
	p.rgb = make([]byte, 0, p.w*p.h*3)
	for y := range p.h {
		for x := range slices.Chunk(from[y*row:y*row+p.w*4], 4) {
			p.rgb = append(p.rgb, x[2], x[1], x[0])
		}
	}
	return p, nil
}

var errNoPicture = errors.New("the machine has no picture yet")

// refused is what QEMU says about a name that it does not know.
func refused(parameter, value string) error {
	return fmt.Errorf("Parameter '%s' does not accept value '%s'", parameter, value) //nolint:staticcheck // the words of QEMU
}

// What an NSEvent is.
const (
	leftDown, leftUp, rightDown, rightUp, moved, leftDrag, rightDrag = 1, 2, 3, 4, 5, 6, 7
	keyDown, keyUp, flagsChanged, otherDown, otherUp                 = 10, 11, 12, 25, 26
)

func uptime() float64 {
	return get[float64](send(class("NSProcessInfo"), "processInfo"), "systemUptime")
}

func (h *host) mouse(kind uint, method string, button int64) {
	size := get[rect](h.view, "bounds").Size
	// The view counts from the lower left.
	at := get[point](h.view, "convertPoint:toView:", point{h.at.X * size.W, (1 - h.at.Y) * size.H}, objc.ID(0))
	e := send(class("NSEvent"), "mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:",
		kind, at, uint(0), uptime(), get[int](send(h.view, "window"), "windowNumber"), objc.ID(0), 0, 1, float32(1))
	if button > 0 { // the event is for the left one otherwise
		const buttonNumber = 3
		event := get[uintptr](e, "CGEvent")
		setEventField(event, buttonNumber, button)
		e = send(class("NSEvent"), "eventWithCGEvent:", event)
	}
	send(h.view, method, e)
}

func (h *host) button(name string, down bool) error {
	switch name {
	case "left":
		if h.pressed = down; down {
			h.mouse(leftDown, "mouseDown:", 0)
		} else {
			h.mouse(leftUp, "mouseUp:", 0)
		}
	case "right":
		if down {
			h.mouse(rightDown, "rightMouseDown:", 1)
		} else {
			h.mouse(rightUp, "rightMouseUp:", 1)
		}
	case "middle":
		if down {
			h.mouse(otherDown, "otherMouseDown:", 2)
		} else {
			h.mouse(otherUp, "otherMouseUp:", 2)
		}
	case "wheel-up", "wheel-down", "wheel-left", "wheel-right":
		if down {
			h.wheel(name)
		}
	default:
		return refused("button", name)
	}
	return nil
}

func (h *host) wheel(name string) {
	const pixels, notch = 0, 30 // three lines, as on most desktops
	var x, y int32
	switch name {
	case "wheel-up":
		y = notch
	case "wheel-down":
		y = -notch
	case "wheel-left":
		x = notch
	case "wheel-right":
		x = -notch
	}
	event := wheelEvent(0, pixels, 2, y, x, 0)
	send(h.view, "scrollWheel:", send(class("NSEvent"), "eventWithCGEvent:", event))
}

// modifiers are the flags of each such key, which include the bit for its side.
var modifiers = map[string]uint{
	"shift": 1<<17 | 0x2, "shift_r": 1<<17 | 0x4, "ctrl": 1<<18 | 0x1, "ctrl_r": 1<<18 | 0x2000,
	"alt": 1<<19 | 0x20, "alt_r": 1<<19 | 0x40, "meta_l": 1<<20 | 0x8, "meta_r": 1<<20 | 0x10,
}

func (h *host) key(name string, down bool) error {
	code, ok := macKeys[name]
	if !ok {
		return refused("key", name)
	}
	if slices.Contains(h.held, name) == down {
		return nil
	}
	kind, method := uint(keyUp), "keyUp:"
	if down {
		kind, method = keyDown, "keyDown:"
		h.held = append(h.held, name)
	} else {
		h.held = slices.DeleteFunc(h.held, func(k string) bool { return k == name })
	}
	if _, ok := modifiers[name]; ok {
		kind, method = flagsChanged, "flagsChanged:"
		h.flags = 0
		for _, k := range h.held {
			h.flags |= modifiers[k]
		}
	}
	// The last two arguments no longer fit in registers. macOS packs them, a byte and then two,
	// but purego gives each eight bytes. So both go in one.
	repeatAndCode := uint64(code) << 16
	send(h.view, method, send(class("NSEvent"), "keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:",
		kind, point{}, h.flags, uptime(), get[int](send(h.view, "window"), "windowNumber"), objc.ID(0), text(""), text(""), repeatAndCode))
	return nil
}

// macKeys has the code of a Mac for each key that QEMU names.
var macKeys = map[string]uint16{
	"a": 0, "s": 1, "d": 2, "f": 3, "h": 4, "g": 5, "z": 6, "x": 7, "c": 8, "v": 9, "b": 11, "q": 12, "w": 13, "e": 14, "r": 15,
	"y": 16, "t": 17, "1": 18, "2": 19, "3": 20, "4": 21, "6": 22, "5": 23, "equal": 24, "9": 25, "7": 26, "minus": 27, "8": 28,
	"0": 29, "bracket_right": 30, "o": 31, "u": 32, "bracket_left": 33, "i": 34, "p": 35, "ret": 36, "l": 37, "j": 38,
	"apostrophe": 39, "k": 40, "semicolon": 41, "backslash": 42, "comma": 43, "slash": 44, "n": 45, "m": 46, "dot": 47, "tab": 48,
	"spc": 49, "grave_accent": 50, "backspace": 51, "esc": 53, "meta_r": 54, "meta_l": 55, "shift": 56, "caps_lock": 57, "alt": 58,
	"ctrl": 59, "shift_r": 60, "alt_r": 61, "ctrl_r": 62, "f5": 96, "f6": 97, "f7": 98, "f3": 99, "f8": 100, "f9": 101, "f11": 103,
	"f10": 109, "f12": 111, "home": 115, "pgup": 116, "delete": 117, "f4": 118, "end": 119, "f2": 120, "pgdn": 121, "f1": 122,
	"left": 123, "right": 124, "down": 125, "up": 126,
}

// An inputEvent is one of QMP's input-send-event.
type inputEvent struct {
	Type string
	Data struct {
		Axis   string
		Value  int
		Button string
		Down   bool
		Key    struct{ Data string }
	}
}

func (h *host) input(events []inputEvent) error {
	moves := false
	for _, e := range events {
		var err error
		switch e.Type {
		case "abs":
			if e.Data.Axis == "x" {
				h.at.X = float64(e.Data.Value) / 32767
			} else {
				h.at.Y = float64(e.Data.Value) / 32767
			}
			moves = true
		case "btn":
			err = h.button(e.Data.Button, e.Data.Down)
		case "key":
			err = h.key(e.Data.Key.Data, e.Data.Down)
		default:
			err = refused("type", e.Type)
		}
		if err != nil {
			return err
		}
	}
	if moves && h.pressed {
		h.mouse(leftDrag, "mouseDragged:", 0)
	} else if moves {
		h.mouse(moved, "mouseMoved:", 0)
	}
	return nil
}

func (h *host) visible() bool { return h.open != 0 && get[bool](h.open, "isVisible") }

// show opens a window for a person, who can also type in it.
func (h *host) show() {
	if h.open == 0 {
		const titled, closable, resizable = 1, 2, 8
		h.open = h.newWindow(size{macWidth, macHeight}, titled|closable|resizable)
		send(h.open, "setTitle:", text("niwa "+string(h.m)))
		send(h.open, "setContentAspectRatio:", size{macWidth, macHeight})
		send(h.open, "center")
	}
	if !h.visible() {
		send(h.view, "removeFromSuperview")
		send(h.open, "setContentView:", h.view)
	}
	const regular = 0
	app := send(class("NSApplication"), "sharedApplication")
	send(app, "setActivationPolicy:", regular)
	send(h.open, "makeKeyAndOrderFront:", objc.ID(0))
	send(h.open, "makeFirstResponder:", h.view)
	send(app, "activateIgnoringOtherApps:", true)
}

// closed puts the machine back into the speck after a person closed the other window.
func (h *host) closed() {
	if h.open == 0 || h.visible() || get[bool](h.open, "isMiniaturized") {
		return
	}
	send(h.open, "setContentView:", objc.ID(0))
	send(h.open, "release")
	h.open = 0
	h.hide()
}

// resize gives the monitor another size. The density decides the scale that macOS picks.
func (h *host) resize(w, height, density int) error {
	var e objc.ID
	display := send(send(send(send(h.vm, "graphicsDevices"), "firstObject"), "displays"), "firstObject")
	if !get[bool](display, "reconfigureWithConfiguration:error:", monitor(w, height, density), unsafe.Pointer(&e)) {
		return failed("change the monitor", e)
	}
	return writeMonitorSize(h.m.dir(), w, height, density)
}

func monitor(w, height, density int) objc.ID {
	return with("VZMacGraphicsDisplayConfiguration", "initWithWidthInPixels:heightInPixels:pixelsPerInch:", w, height, density)
}

// do runs one command of QMP. Those that QEMU does not have start with niwa.
func (h *host) do(command string, args json.RawMessage) (answer any, err error) {
	var a struct {
		Filename, Format, Tag string
		Events                []inputEvent
		W, H, Density, Head   int
	}
	if len(args) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, err
		}
	}
	now := func(f func() error) error { return onMain(func(done func(error)) { done(f()) }) }
	answer = struct{}{}
	switch command {
	case "qmp_capabilities":
	case "screendump":
		var p picture
		for range 100 { // it has none for a moment after a start
			if err = now(func() (err error) { p, err = h.picture(); return err }); !errors.Is(err, errNoPicture) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if errors.Is(err, errNoPicture) || a.Head > 0 { // black, as in QEMU
			p, err = picture{macWidth, macHeight, make([]byte, macWidth*macHeight*3)}, nil
		}
		if err == nil {
			err = p.write(a.Filename, a.Format)
		}
	case "input-send-event":
		err = now(func() error { return h.input(a.Events) })
	case "stop":
		err = onMain(func(done func(error)) { send(h.vm, "pauseWithCompletionHandler:", then("pause", done)) })
	case "cont":
		err = onMain(func(done func(error)) {
			if !get[bool](h.vm, "canResume") {
				done(nil)
				return
			}
			send(h.vm, "resumeWithCompletionHandler:", then("go on", done))
		})
	case "quit":
		_ = onMain(func(done func(error)) { send(h.vm, "stopWithCompletionHandler:", then("stop", done)) })
		defer time.AfterFunc(100*time.Millisecond, func() { h.exit(0) })
	case "query-vnc":
		watching := []any{}
		err = now(func() error {
			if h.visible() {
				watching = append(watching, struct{}{})
			}
			return nil
		})
		answer = map[string]any{"clients": watching}
	case "niwa-save":
		err = onMain(func(done func(error)) { h.save(a.Tag, done) })
	case "niwa-load":
		err = onMain(func(done func(error)) { h.load(a.Tag, done) })
	case "niwa-view":
		err = now(func() error { h.show(); return nil })
	case "niwa-size":
		err = now(func() error { return h.resize(a.W, a.H, a.Density) })
	default:
		err = fmt.Errorf("no command %s", command)
	}
	return answer, err
}

func (h *host) exit(code int) {
	_ = os.Remove(h.file("vm.pid"))
	_ = os.Remove(h.file("qmp.sock"))
	os.Exit(code)
}

func (h *host) serve(c net.Conn) {
	defer c.Close()
	to, from := json.NewEncoder(c), json.NewDecoder(c)
	if to.Encode(map[string]any{"QMP": struct{}{}}) != nil {
		return
	}
	for {
		var ask struct {
			Execute   string
			Arguments json.RawMessage
		}
		if from.Decode(&ask) != nil {
			return
		}
		answer, err := h.do(ask.Execute, ask.Arguments)
		reply := map[string]any{"return": answer}
		if err != nil {
			reply = map[string]any{"error": map[string]string{"desc": err.Error()}}
		}
		if to.Encode(reply) != nil {
			return
		}
	}
}

// hostMac starts a macOS machine and stays until it is off. How is what boot knows, or "load"
// for the saved state of the tag.
func hostMac(m machine, how, tag string) error {
	if err := loadFrameworks(); err != nil {
		return err
	}
	h := &host{m: m}
	app := send(class("NSApplication"), "sharedApplication")
	send(app, "setActivationPolicy:", inBackground)
	_ = os.Remove(h.file("qmp.sock"))
	socket, err := net.Listen("unix", h.file("qmp.sock"))
	if err != nil {
		return err
	}
	go func() {
		err := onMain(func(done func(error)) {
			if how == "load" {
				h.load(tag, done)
			} else {
				h.boot(how, done)
			}
		})
		if err == nil {
			err = os.WriteFile(h.file("vm.pid"), []byte(strconv.Itoa(os.Getpid())), 0o644)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			h.exit(1)
		}
		go h.watch()
		go h.relay()
		for {
			c, err := socket.Accept()
			if err != nil {
				return
			}
			go h.serve(c)
		}
	}()
	send(app, "run")
	return nil
}

// relay takes connections for the SSH server of the machine, see relayMac.
func (h *host) relay() {
	_ = os.Remove(h.file("ssh.sock"))
	socket, err := net.Listen("unix", h.file("ssh.sock"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	for {
		c, err := socket.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			var inside *os.File
			err := onMain(func(done func(error)) {
				device := send(send(h.vm, "socketDevices"), "firstObject")
				send(device, "connectToPort:completionHandler:", uint32(relayPort), objc.NewBlock(func(_ objc.Block, connection, e objc.ID) {
					err := failed("reach the relay in the machine", e)
					if err == nil { // the connection closes its own file when it goes away
						var fd int
						if fd, err = syscall.Dup(get[int](connection, "fileDescriptor")); err == nil {
							inside = os.NewFile(uintptr(fd), "relay")
						}
					}
					done(err)
				}))
			})
			if err != nil {
				return
			}
			defer inside.Close()
			join(c, inside)
		}()
	}
}

// watch ends the process when the system of the machine turns itself off. A load also stops
// the machine, for less than that.
func (h *host) watch() {
	for off := 0; off < 20; time.Sleep(100 * time.Millisecond) {
		state := 0
		_ = onMain(func(done func(error)) { state = h.state(); h.closed(); done(nil) })
		if state == stopped {
			off++
		} else {
			off = 0
		}
	}
	h.exit(0)
}

// installMac writes the system of an IPSW file to the disk of a new machine.
func installMac(m machine, ipsw string) error {
	if err := loadFrameworks(); err != nil {
		return err
	}
	send(class("NSApplication"), "sharedApplication")
	h := &host{m: m}
	go func() {
		err := onMain(func(done func(error)) {
			send(class("VZMacOSRestoreImage"), "loadFileURL:completionHandler:", fileURL(ipsw), objc.NewBlock(func(_ objc.Block, image, e objc.ID) {
				if err := failed("read "+ipsw, e); err != nil {
					done(err)
					return
				}
				send(image, "retain")
				block := objc.NewBlock(func(objc.Block) { h.install(image, ipsw, done) })
				dispatchAsync(mainQueue, block)
			}))
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	send(send(class("NSApplication"), "sharedApplication"), "run")
	return nil
}

func (h *host) install(image objc.ID, ipsw string, done func(error)) {
	needs := send(image, "mostFeaturefulSupportedConfiguration")
	if needs == 0 {
		done(errors.New("this Mac cannot run the macOS of " + ipsw))
		return
	}
	model := send(needs, "hardwareModel")
	write := func(file string, data objc.ID) {
		send(data, "writeToFile:atomically:", text(h.file(file)), true)
	}
	write("model", send(model, "dataRepresentation"))
	write("id", send(create("VZMacMachineIdentifier"), "dataRepresentation"))
	err := os.WriteFile(h.file("address"), []byte(goText(send(send(class("VZMACAddress"), "randomLocallyAdministeredAddress"), "string"))), 0o644)
	var e objc.ID
	const overwrite = 1
	with("VZMacAuxiliaryStorage", "initCreatingStorageAtURL:hardwareModel:options:error:", fileURL(h.file("aux")), model, uint(overwrite), unsafe.Pointer(&e))
	if err := errors.Join(err, failed("make its firmware", e), emptyFile(h.file("disk"), macDisk<<30), h.fresh()); err != nil {
		done(err)
		return
	}
	installer := send(with("VZMacOSInstaller", "initWithVirtualMachine:restoreImageURL:", h.vm, fileURL(ipsw)), "retain")
	send(installer, "installWithCompletionHandler:", then("install macOS", done))
}

func emptyFile(path string, bytes int64) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return errors.Join(f.Truncate(bytes), f.Close())
}

// newestMac is the address of the newest macOS that runs on this Mac.
func newestMac() (address string, err error) {
	if err := loadFrameworks(); err != nil {
		return "", err
	}
	got := make(chan error, 1)
	send(class("VZMacOSRestoreImage"), "fetchLatestSupportedWithCompletionHandler:", objc.NewBlock(func(_ objc.Block, image, e objc.ID) {
		if image != 0 {
			address = goText(send(send(image, "URL"), "absoluteString"))
		}
		got <- failed("ask Apple for the newest macOS", e)
	}))
	return address, <-got
}

// newIdentity makes a copy of a machine another one. Two with one identity cannot run at the
// same time.
func newIdentity(dir string) error {
	if err := loadFrameworks(); err != nil {
		return err
	}
	if !get[bool](send(create("VZMacMachineIdentifier"), "dataRepresentation"), "writeToFile:atomically:", text(filepath.Join(dir, "id")), true) {
		return errors.New("cannot write its identity")
	}
	address := goText(send(send(class("VZMACAddress"), "randomLocallyAdministeredAddress"), "string"))
	return os.WriteFile(filepath.Join(dir, "address"), []byte(address), 0o644)
}

// signed is a copy of this program that macOS lets start machines. The signature needs no
// account, but a program that was downloaded or built does not have it.
func signed() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	i, err := os.Stat(self)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home(), "mac-host")
	path := filepath.Join(dir, fmt.Sprintf("niwa-%x-%x", i.Size(), i.ModTime().UnixNano()))
	if _, err := os.Stat(path); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return path, err
	}
	if err := errors.Join(os.RemoveAll(dir), os.MkdirAll(dir, 0o755)); err != nil { // those of older versions, which can still run
		return "", err
	}
	rights := filepath.Join(dir, "rights.plist")
	if err := os.WriteFile(rights, []byte(macRights), 0o644); err != nil {
		return "", err
	}
	draft := path + ".new"
	for _, c := range [][]string{{"cp", self, draft}, {"chmod", "755", draft}, {"codesign", "--force", "--sign", "-", "--entitlements", rights, draft}} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			return "", fmt.Errorf("sign niwa for Apple's Virtualization framework: %w\n%s", err, out)
		}
	}
	return path, os.Rename(draft, path)
}

const macRights = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>com.apple.security.virtualization</key><true/></dict></plist>
`

// write saves the picture as the screendump of QEMU does.
func (p picture) write(path, format string) error {
	if format == "ppm" {
		return os.WriteFile(path, p.ppm(), 0o644)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, p.image()); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}
