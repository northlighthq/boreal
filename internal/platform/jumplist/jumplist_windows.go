package jumplist

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const Supported = true

const (
	clsctxInproc = 1
	vtLPWSTR     = 31
	maxArgs      = 1024
	mostMethods  = 21
	themeKey     = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	themeValue   = "SystemUsesLightTheme"

	errAccessDenied = windows.Errno(0x80070005)
)

const (
	queryInterface = 0
	release        = 2

	listBegin          = 4
	listAppendCategory = 5
	listAddTasks       = 7
	listCommit         = 8
	listAbort          = 11

	arrayCount = 3
	arrayAt    = 4
	arrayAdd   = 5

	linkGetArgs = 10
	linkSetArgs = 11
	linkSetIcon = 17
	linkSetPath = 20

	storeSetValue = 6
	storeCommit   = 7
)

var (
	procCoCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

	clsidDestinationList = windows.GUID{Data1: 0x77f10cf0, Data2: 0x3db5, Data3: 0x4966, Data4: [8]byte{0xb5, 0x20, 0xb7, 0xc5, 0x4f, 0xd3, 0x5e, 0xd6}}
	clsidCollection      = windows.GUID{Data1: 0x2d3468c1, Data2: 0x36a7, Data3: 0x43b6, Data4: [8]byte{0xac, 0x24, 0xd3, 0xf0, 0x2f, 0xd9, 0x60, 0x7a}}
	clsidShellLink       = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}

	iidDestinationList = windows.GUID{Data1: 0x6332debf, Data2: 0x87b5, Data3: 0x4670, Data4: [8]byte{0x90, 0xc0, 0x5e, 0x57, 0xb4, 0x08, 0xa4, 0x9e}}
	iidArray           = windows.GUID{Data1: 0x92ca9dcd, Data2: 0x5622, Data3: 0x4bba, Data4: [8]byte{0xa8, 0x05, 0x5e, 0x9f, 0x54, 0x1b, 0xd8, 0xc9}}
	iidCollection      = windows.GUID{Data1: 0x5632b1a4, Data2: 0xe38a, Data3: 0x400a, Data4: [8]byte{0x92, 0x8a, 0xd4, 0xcd, 0x63, 0x23, 0x02, 0x95}}
	iidShellLink       = windows.GUID{Data1: 0x000214f9, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPropertyStore   = windows.GUID{Data1: 0x886d8eeb, Data2: 0x8cf2, Data3: 0x4446, Data4: [8]byte{0x8d, 0x02, 0xcd, 0xba, 0x1d, 0xbd, 0xcf, 0x99}}

	titleKey = propertyKey{
		format: windows.GUID{Data1: 0xf29f85e0, Data2: 0x4ff9, Data3: 0x1068, Data4: [8]byte{0xab, 0x91, 0x08, 0x00, 0x2b, 0x27, 0xb3, 0xd9}},
		id:     2,
	}
)

type propertyKey struct {
	format windows.GUID
	id     uint32
}

type propVariant struct {
	kind     uint16
	reserved [3]uint16
	text     *uint16
	extra    uintptr
}

type object struct {
	methods *[mostMethods]uintptr
}

//go:uintptrescapes
func (object *object) call(method int, args ...uintptr) error {
	all := append([]uintptr{uintptr(unsafe.Pointer(object))}, args...)
	result, _, _ := syscall.SyscallN(object.methods[method], all...)

	if int32(result) < 0 {
		return windows.Errno(uint32(result))
	}

	return nil
}

func (object *object) release() {
	object.call(release)
}

func create(class, iid *windows.GUID) (*object, error) {
	created := new(*object)
	result, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(class)), 0, clsctxInproc, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(created)))

	if int32(result) < 0 {
		return nil, windows.Errno(uint32(result))
	}

	return *created, nil
}

func LightTheme() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, themeKey, registry.QUERY_VALUE)

	if err != nil {
		return false
	}

	defer key.Close()

	value, _, err := key.GetIntegerValue(themeValue)
	return err == nil && value != 0
}

func Set(menu Menu) ([]string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(windows.S_FALSE) {
		return nil, fmt.Errorf("jumplist: init: %w", err)
	}

	defer windows.CoUninitialize()

	exe, err := os.Executable()

	if err != nil {
		return nil, fmt.Errorf("jumplist: executable: %w", err)
	}

	list, err := create(&clsidDestinationList, &iidDestinationList)

	if err != nil {
		return nil, fmt.Errorf("jumplist: create: %w", err)
	}

	defer list.release()

	removed, err := begin(list)

	if err != nil {
		return nil, fmt.Errorf("jumplist: begin: %w", err)
	}

	if err := fill(list, exe, menu, removed); err != nil {
		list.call(listAbort)
		return nil, fmt.Errorf("jumplist: fill: %w", err)
	}

	if err := list.call(listCommit); err != nil {
		return nil, fmt.Errorf("jumplist: commit: %w", err)
	}

	return removed, nil
}

func begin(list *object) ([]string, error) {
	slots, array := new(uint32), new(*object)

	if err := list.call(listBegin, uintptr(unsafe.Pointer(slots)), uintptr(unsafe.Pointer(&iidArray)), uintptr(unsafe.Pointer(array))); err != nil {
		return nil, err
	}

	defer (*array).release()

	count := new(uint32)

	if err := (*array).call(arrayCount, uintptr(unsafe.Pointer(count))); err != nil {
		return nil, err
	}

	var removed []string

	for index := range *count {
		link := new(*object)

		if (*array).call(arrayAt, uintptr(index), uintptr(unsafe.Pointer(&iidShellLink)), uintptr(unsafe.Pointer(link))) != nil {
			continue
		}

		buffer := new([maxArgs]uint16)
		err := (*link).call(linkGetArgs, uintptr(unsafe.Pointer(buffer)), maxArgs)
		(*link).release()

		if err == nil {
			removed = append(removed, windows.UTF16ToString(buffer[:]))
		}
	}

	return removed, nil
}

func fill(list *object, exe string, menu Menu, removed []string) error {
	skip := map[string]struct{}{}

	for _, args := range removed {
		skip[args] = struct{}{}
	}

	for _, category := range menu.Categories {
		var items []Item

		for _, item := range category.Items {
			if _, ok := skip[item.Args]; !ok {
				items = append(items, item)
			}
		}

		title, err := windows.UTF16PtrFromString(category.Title)

		if err != nil {
			return err
		}

		err = withItems(exe, items, func(array *object) error {
			return list.call(listAppendCategory, uintptr(unsafe.Pointer(title)), uintptr(unsafe.Pointer(array)))
		})

		if err != nil && err != errAccessDenied {
			return err
		}
	}

	return withItems(exe, menu.Tasks, func(array *object) error {
		return list.call(listAddTasks, uintptr(unsafe.Pointer(array)))
	})
}

func withItems(exe string, items []Item, use func(array *object) error) error {
	if len(items) == 0 {
		return nil
	}

	array, err := create(&clsidCollection, &iidCollection)

	if err != nil {
		return err
	}

	defer array.release()

	for _, item := range items {
		link, err := newLink(exe, item)

		if err != nil {
			return err
		}

		err = array.call(arrayAdd, uintptr(unsafe.Pointer(link)))
		link.release()

		if err != nil {
			return err
		}
	}

	return use(array)
}

func newLink(exe string, item Item) (*object, error) {
	path, err := windows.UTF16PtrFromString(exe)

	if err != nil {
		return nil, err
	}

	args, err := windows.UTF16PtrFromString(item.Args)

	if err != nil {
		return nil, err
	}

	title, err := windows.UTF16PtrFromString(item.Title)

	if err != nil {
		return nil, err
	}

	icon := path

	if item.Icon != "" {
		icon, err = windows.UTF16PtrFromString(item.Icon)

		if err != nil {
			return nil, err
		}
	}

	link, err := create(&clsidShellLink, &iidShellLink)

	if err != nil {
		return nil, err
	}

	if err := describe(link, path, args, title, icon); err != nil {
		link.release()
		return nil, err
	}

	return link, nil
}

func describe(link *object, path, args, title, icon *uint16) error {
	if err := link.call(linkSetPath, uintptr(unsafe.Pointer(path))); err != nil {
		return err
	}

	if err := link.call(linkSetArgs, uintptr(unsafe.Pointer(args))); err != nil {
		return err
	}

	if err := link.call(linkSetIcon, uintptr(unsafe.Pointer(icon)), 0); err != nil {
		return err
	}

	store := new(*object)

	if err := link.call(queryInterface, uintptr(unsafe.Pointer(&iidPropertyStore)), uintptr(unsafe.Pointer(store))); err != nil {
		return err
	}

	defer (*store).release()

	value := &propVariant{kind: vtLPWSTR, text: title}

	if err := (*store).call(storeSetValue, uintptr(unsafe.Pointer(&titleKey)), uintptr(unsafe.Pointer(value))); err != nil {
		return err
	}

	return (*store).call(storeCommit)
}
