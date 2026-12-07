//go:build windows

package app

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"runtime"
	"syscall"
	"unsafe"
)

// Windows 自带的 HEIF 解码器（随「HEIF 图像扩展」安装）通过 Shell 缩略图
// 接口暴露出来。借它解 HEIC 就不用随包分发解码器，系统没装扩展时返回
// 错误，由调用方回退 ffmpeg。

var (
	modshell32 = syscall.NewLazyDLL("shell32.dll")
	modole32   = syscall.NewLazyDLL("ole32.dll")
	moduser32  = syscall.NewLazyDLL("user32.dll")
	modgdi32   = syscall.NewLazyDLL("gdi32.dll")

	procSHCreateItemFromParsingName = modshell32.NewProc("SHCreateItemFromParsingName")
	procCoInitializeEx              = modole32.NewProc("CoInitializeEx")
	procCoUninitialize              = modole32.NewProc("CoUninitialize")
	procGetDC                       = moduser32.NewProc("GetDC")
	procReleaseDC                   = moduser32.NewProc("ReleaseDC")
	procGetDIBits                   = modgdi32.NewProc("GetDIBits")
	procDeleteObject                = modgdi32.NewProc("DeleteObject")
	procGetObjectW                  = modgdi32.NewProc("GetObjectW")
)

// IID_IShellItemImageFactory
var iidShellItemImageFactory = syscall.GUID{Data1: 0xbcc18b79, Data2: 0xba16, Data3: 0x442f, Data4: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b}}

const (
	coinitApartmentThreaded = 0x2
	// SIIGBF_THUMBNAILONLY 让拿不到真缩略图时直接失败，而不是给一个通用图标；
	// SIIGBF_BIGGERSIZEOK 允许取比要求更大的图再缩。
	siigbfThumbnailOnly = 0x8
	siigbfBiggerSizeOK  = 0x1
	dibRGBColors        = 0
)

type shellSize struct{ cx, cy int32 }

// bitmap 是 Win32 BITMAP 的前几个字段，只用 GetObjectW 取宽高。
type winBitmap struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       uintptr
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

// systemHEIF decodes the HEIC file at path to JPEG with the system thumbnail
// provider, at up to 512 px on the longer side.
func systemHEIF(path string) ([]byte, error) {
	// COM 按 OS 线程初始化：goroutine 中途换线程会让接口指针失效，先锁线程。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Shell 扩展要求调用线程初始化 COM；解码跑在临时 goroutine 上，通常没初始化。
	if hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded); int32(hr) >= 0 {
		defer procCoUninitialize.Call()
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var item unsafe.Pointer
	if hr, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(p)), 0,
		uintptr(unsafe.Pointer(&iidShellItemImageFactory)), uintptr(unsafe.Pointer(&item))); int32(hr) < 0 || item == nil {
		return nil, fmt.Errorf("shell item: hresult 0x%x", uint32(hr))
	}
	defer comRelease(item)

	// IShellItemImageFactory::GetImage 是 vtable 第 4 项（IUnknown 三项之后）。
	getImage := *(*uintptr)(unsafe.Pointer(uintptr(*(*unsafe.Pointer)(item)) + 3*unsafe.Sizeof(uintptr(0))))
	sz := shellSize{cx: 512, cy: 512}
	var hbm uintptr
	if hr, _, _ := syscall.SyscallN(getImage, uintptr(item), uintptr(unsafe.Pointer(&sz)),
		siigbfThumbnailOnly|siigbfBiggerSizeOK, uintptr(unsafe.Pointer(&hbm))); int32(hr) < 0 || hbm == 0 {
		return nil, fmt.Errorf("shell thumbnail: hresult 0x%x", uint32(hr))
	}
	defer procDeleteObject.Call(hbm)

	var bm winBitmap
	if n, _, _ := procGetObjectW.Call(hbm, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); n == 0 {
		return nil, fmt.Errorf("bitmap size: %v", syscall.GetLastError())
	}
	w, h := int(bm.bmWidth), int(bm.bmHeight)
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return nil, fmt.Errorf("bitmap size: %dx%d", w, h)
	}

	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return nil, fmt.Errorf("get dc: %v", syscall.GetLastError())
	}
	defer procReleaseDC.Call(0, hdc)
	buf := make([]byte, w*h*4)
	bi := bitmapInfoHeader{biSize: 40, biWidth: int32(w), biHeight: -int32(h), biPlanes: 1, biBitCount: 32}
	if n, _, _ := procGetDIBits.Call(hdc, hbm, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bi)), dibRGBColors); n == 0 {
		return nil, fmt.Errorf("get dibits: %v", syscall.GetLastError())
	}

	// GetDIBits 给的是 BGRA（自上而下），转成 RGBA 供 JPEG 编码。
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(buf); i += 4 {
		img.Pix[i] = buf[i+2]
		img.Pix[i+1] = buf[i+1]
		img.Pix[i+2] = buf[i]
		img.Pix[i+3] = 255
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// comRelease calls IUnknown::Release, vtable 第 3 项。
func comRelease(p unsafe.Pointer) {
	release := *(*uintptr)(unsafe.Pointer(uintptr(*(*unsafe.Pointer)(p)) + 2*unsafe.Sizeof(uintptr(0))))
	syscall.SyscallN(release, uintptr(p))
}
