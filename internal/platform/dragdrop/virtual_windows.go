package dragdrop

import (
	"encoding/binary"
	"io"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	tymedIStream = 4
	dataDirGet   = 1
	gmemMoveable = 0x0002
	gmemZeroInit = 0x0040
	vkLButton    = 0x01
	keyDown      = 0x8000
	sFalse       = 1
	eNotImpl     = 0x80004001
	eInvalidArg  = 0x80070057
	eOutOfMemory = 0x8007000e
	dvEFormatEtc = 0x80040064
	dvELIndex    = 0x80040068
	oleENoAdvise = 0x80040003
	stgEDenied   = 0x80030005
	stgERead     = 0x8003001e
	stgTyStream  = 2

	fdAttributes  = 0x00000004
	fdWritesTime  = 0x00000020
	fdFileSize    = 0x00000040
	fdProgressUI  = 0x00004000
	fdUnicode     = 0x80000000
	attrDirectory = 0x10
	attrNormal    = 0x80
	maxPath       = 260
	descriptorLen = 592
	nameOffset    = 72
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procRegisterFormat       = user32.NewProc("RegisterClipboardFormatW")
	procGetAsyncKeyState     = user32.NewProc("GetAsyncKeyState")
	procGlobalAlloc          = kernel32.NewProc("GlobalAlloc")
	procGlobalLock           = kernel32.NewProc("GlobalLock")
	procGlobalUnlock         = kernel32.NewProc("GlobalUnlock")
	procSHCreateStdEnumFmtEt = shell32.NewProc("SHCreateStdEnumFmtEtc")

	iidStream           = windows.GUID{Data1: 0x0000000c, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidSequentialStream = windows.GUID{Data1: 0x0c733a30, Data2: 0x2a1c, Data3: 0x11ce, Data4: [8]byte{0xad, 0xe5, 0x00, 0xaa, 0x00, 0x44, 0x77, 0x3d}}

	formatsOnce              sync.Once
	cfDescriptor, cfContents uint16

	live   = map[uintptr]any{}
	liveMu sync.Mutex
)

type statStg struct {
	name     uintptr
	kind     uint32
	size     uint64
	mtime    windows.Filetime
	ctime    windows.Filetime
	atime    windows.Filetime
	mode     uint32
	locks    uint32
	clsid    windows.GUID
	state    uint32
	reserved uint32
}

type dataVtbl struct {
	queryInterface, addRef, release                    uintptr
	getData, getDataHere, queryGetData, getCanonical   uintptr
	setData, enumFormatEtc, dAdvise, dUnadvise, enumDA uintptr
}

type dataObject struct {
	vtbl  *dataVtbl
	refs  int32
	files []VirtualFile
}

type streamVtbl struct {
	queryInterface, addRef, release           uintptr
	read, write                               uintptr
	seek, setSize, copyTo, commit, revert     uintptr
	lockRegion, unlockRegion, stat, cloneFunc uintptr
}

type stream struct {
	vtbl   *streamVtbl
	refs   int32
	file   VirtualFile
	source io.ReadSeekCloser
}

func keep(pointer uintptr, value any) {
	liveMu.Lock()
	live[pointer] = value
	liveMu.Unlock()
}

func lookup(pointer uintptr) any {
	liveMu.Lock()
	defer liveMu.Unlock()

	return live[pointer]
}

func forget(pointer uintptr) {
	liveMu.Lock()
	delete(live, pointer)
	liveMu.Unlock()
}

func registerFormats() {
	formatsOnce.Do(func() {
		for name, dst := range map[string]*uint16{"FileGroupDescriptorW": &cfDescriptor, "FileContents": &cfContents} {
			encoded, _ := windows.UTF16PtrFromString(name)
			id, _, _ := procRegisterFormat.Call(uintptr(unsafe.Pointer(encoded)))
			*dst = uint16(id)
		}
	})
}

var dataTable = &dataVtbl{
	queryInterface: syscall.NewCallback(func(this uintptr, riid *windows.GUID, ppv *uintptr) uintptr {
		if *riid != iidUnknown && *riid != iidDataObject {
			*ppv = 0
			return eNoInterface
		}

		addRef(this)
		*ppv = this
		return sOK
	}),
	addRef:  syscall.NewCallback(addRef),
	release: syscall.NewCallback(release),
	getData: syscall.NewCallback(func(this uintptr, formatEtc *formatEtc, stgMedium *stgMedium) uintptr {
		object, ok := lookup(this).(*dataObject)

		if !ok || formatEtc == nil || stgMedium == nil {
			return eInvalidArg
		}

		return object.getData(formatEtc, stgMedium)
	}),
	getDataHere: syscall.NewCallback(func(this, flags, memory uintptr) uintptr { return eNotImpl }),
	queryGetData: syscall.NewCallback(func(this uintptr, formatEtc *formatEtc) uintptr {
		object, ok := lookup(this).(*dataObject)

		if !ok || formatEtc == nil {
			return eInvalidArg
		}

		return object.supports(formatEtc)
	}),
	getCanonical: syscall.NewCallback(func(this, in uintptr, out *formatEtc) uintptr {
		if out != nil {
			out.ptd = 0
		}

		return eNotImpl
	}),
	setData: syscall.NewCallback(func(this, flags, memory, release uintptr) uintptr { return eNotImpl }),
	enumFormatEtc: syscall.NewCallback(func(this, dir uintptr, out *uintptr) uintptr {
		if dir != dataDirGet {
			return eNotImpl
		}

		fmts := [2]formatEtc{
			{format: cfDescriptor, aspect: dvAspectContent, index: -1, tymed: tymedHGlobal},
			{format: cfContents, aspect: dvAspectContent, index: -1, tymed: tymedIStream},
		}
		hr, _, _ := procSHCreateStdEnumFmtEt.Call(uintptr(len(fmts)), uintptr(unsafe.Pointer(&fmts[0])), uintptr(unsafe.Pointer(out)))
		return hr
	}),
	dAdvise:   syscall.NewCallback(func(this, format, flags, sink, conn uintptr) uintptr { return oleENoAdvise }),
	dUnadvise: syscall.NewCallback(func(this, conn uintptr) uintptr { return oleENoAdvise }),
	enumDA:    syscall.NewCallback(func(this, out uintptr) uintptr { return oleENoAdvise }),
}

var streamTable = &streamVtbl{
	queryInterface: syscall.NewCallback(func(this uintptr, riid *windows.GUID, ppv *uintptr) uintptr {
		if *riid != iidUnknown && *riid != iidStream && *riid != iidSequentialStream {
			*ppv = 0
			return eNoInterface
		}

		addRef(this)
		*ppv = this
		return sOK
	}),
	addRef:  syscall.NewCallback(addRef),
	release: syscall.NewCallback(release),
	read: syscall.NewCallback(func(this uintptr, buf *byte, size uintptr, done *uint32) uintptr {
		source, ok := lookup(this).(*stream)

		if !ok || buf == nil {
			return eInvalidArg
		}

		return source.read(unsafe.Slice(buf, uint32(size)), done)
	}),
	write: syscall.NewCallback(func(this, buf, size, done uintptr) uintptr { return stgEDenied }),
	seek: syscall.NewCallback(func(this, move, origin uintptr, pos *uint64) uintptr {
		source, ok := lookup(this).(*stream)

		if !ok {
			return eInvalidArg
		}

		return source.seek(int64(move), int(uint32(origin)), pos)
	}),
	setSize: syscall.NewCallback(func(this, size uintptr) uintptr { return stgEDenied }),
	copyTo:  syscall.NewCallback(func(this, dst, size, read, written uintptr) uintptr { return eNotImpl }),
	commit:  syscall.NewCallback(func(this, flags uintptr) uintptr { return sOK }),
	revert:  syscall.NewCallback(func(this uintptr) uintptr { return sOK }),
	lockRegion: syscall.NewCallback(func(this, off, size, kind uintptr) uintptr {
		return eNotImpl
	}),
	unlockRegion: syscall.NewCallback(func(this, off, size, kind uintptr) uintptr {
		return eNotImpl
	}),
	stat: syscall.NewCallback(func(this uintptr, st *statStg, flags uintptr) uintptr {
		source, ok := lookup(this).(*stream)

		if !ok || st == nil {
			return eInvalidArg
		}

		*st = statStg{kind: stgTyStream, size: uint64(source.file.Size), mtime: filetime(source.file)}
		return sOK
	}),
	cloneFunc: syscall.NewCallback(func(this, out uintptr) uintptr { return eNotImpl }),
}

func addRef(this uintptr) uintptr {
	switch value := lookup(this).(type) {
	case *dataObject:
		value.refs++
		return uintptr(value.refs)
	case *stream:
		value.refs++
		return uintptr(value.refs)
	}

	return 0
}

func release(this uintptr) uintptr {
	switch value := lookup(this).(type) {
	case *dataObject:
		value.refs--

		if value.refs <= 0 {
			forget(this)
		}

		return uintptr(max(value.refs, 0))
	case *stream:
		value.refs--

		if value.refs <= 0 {
			forget(this)

			if value.source != nil {
				go value.source.Close()
			}
		}

		return uintptr(max(value.refs, 0))
	}

	return 0
}

func (object *dataObject) supports(formatEtc *formatEtc) uintptr {
	switch {
	case formatEtc.format == cfDescriptor && formatEtc.tymed&tymedHGlobal != 0:
		return sOK
	case formatEtc.format == cfContents && formatEtc.tymed&tymedIStream != 0:
		return sOK
	}

	return dvEFormatEtc
}

func (object *dataObject) getData(formatEtc *formatEtc, medium *stgMedium) uintptr {
	if hr := object.supports(formatEtc); hr != sOK {
		return hr
	}

	if formatEtc.format == cfDescriptor {
		global, ok := descriptorGlobal(object.files)

		if !ok {
			return eOutOfMemory
		}

		*medium = stgMedium{tymed: tymedHGlobal, hGlobal: global}
		return sOK
	}

	index := int(formatEtc.index)

	if index < 0 || index >= len(object.files) || object.files[index].Dir {
		return dvELIndex
	}

	source := &stream{vtbl: streamTable, refs: 1, file: object.files[index]}
	pointer := uintptr(unsafe.Pointer(source))
	keep(pointer, source)
	*medium = stgMedium{tymed: tymedIStream, hGlobal: pointer}
	return sOK
}

func (stream *stream) open() bool {
	if stream.source != nil {
		return true
	}

	closer, err := stream.file.Open()

	if err != nil {
		return false
	}

	stream.source = closer
	return true
}

func (stream *stream) read(buf []byte, done *uint32) uintptr {
	if !stream.open() {
		return stgERead
	}

	count, err := io.ReadFull(stream.source, buf)

	if done != nil {
		*done = uint32(count)
	}

	switch err {
	case nil:
		return sOK
	case io.EOF, io.ErrUnexpectedEOF:
		return sFalse
	}

	return stgERead
}

func (stream *stream) seek(move int64, origin int, pos *uint64) uintptr {
	if !stream.open() {
		return stgERead
	}

	count, err := stream.source.Seek(move, origin)

	if err != nil {
		return eInvalidArg
	}

	if pos != nil {
		*pos = uint64(count)
	}

	return sOK
}

func filetime(virtualFile VirtualFile) windows.Filetime {
	if virtualFile.ModTime.IsZero() {
		return windows.Filetime{}
	}

	return windows.NsecToFiletime(virtualFile.ModTime.UnixNano())
}

func descriptors(files []VirtualFile) []byte {
	buf := make([]byte, 4+len(files)*descriptorLen)
	binary.LittleEndian.PutUint32(buf, uint32(len(files)))

	for index, virtualFile := range files {
		data := buf[4+index*descriptorLen : 4+(index+1)*descriptorLen]
		attrs := uint32(attrNormal)

		if virtualFile.Dir {
			attrs = attrDirectory
		}

		ft := filetime(virtualFile)
		binary.LittleEndian.PutUint32(data[0:], fdAttributes|fdWritesTime|fdFileSize|fdProgressUI|fdUnicode)
		binary.LittleEndian.PutUint32(data[36:], attrs)
		binary.LittleEndian.PutUint32(data[56:], ft.LowDateTime)
		binary.LittleEndian.PutUint32(data[60:], ft.HighDateTime)
		binary.LittleEndian.PutUint32(data[64:], uint32(uint64(virtualFile.Size)>>32))
		binary.LittleEndian.PutUint32(data[68:], uint32(virtualFile.Size))

		name := utf16.Encode([]rune(virtualFile.Name))

		if len(name) >= maxPath {
			name = name[:maxPath-1]
		}

		for next, column := range name {
			binary.LittleEndian.PutUint16(data[nameOffset+2*next:], column)
		}
	}

	return buf
}

func descriptorGlobal(files []VirtualFile) (uintptr, bool) {
	raw := descriptors(files)
	handle, _, _ := procGlobalAlloc.Call(gmemMoveable|gmemZeroInit, uintptr(len(raw)))

	if handle == 0 {
		return 0, false
	}

	pointer, _, _ := procGlobalLock.Call(handle)

	if pointer == 0 {
		return 0, false
	}

	copy(unsafe.Slice((*byte)(unsafe.Add(nil, pointer)), len(raw)), raw)
	procGlobalUnlock.Call(handle)
	return handle, true
}

func DragVirtual(files []VirtualFile) error {
	if len(files) == 0 {
		return nil
	}

	if state, _, _ := procGetAsyncKeyState.Call(vkLButton); state&keyDown == 0 {
		return ErrReleased
	}

	procOleInitialize.Call(0)
	registerFormats()

	object := &dataObject{vtbl: dataTable, refs: 1, files: files}
	pointer := uintptr(unsafe.Pointer(object))
	keep(pointer, object)
	defer release(pointer)

	var effect uint32
	hr, _, _ := procDoDragDrop.Call(pointer, uintptr(unsafe.Pointer(source)), dropEffectCopy, uintptr(unsafe.Pointer(&effect)))

	if hr != dragDropSDrop && hr != dragDropSCancel {
		return windows.Errno(hr)
	}

	return nil
}
