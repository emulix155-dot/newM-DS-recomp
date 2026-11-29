//go:build windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000
	wsBorder           = 0x00800000
	wsVScroll          = 0x00200000
	wsExClientEdge     = 0x00000200
	esAutoHScroll      = 0x0080
	esMultiline        = 0x0004
	esAutoVScroll      = 0x0040
	esReadOnly         = 0x0800
	bsPushButton       = 0x00000000
	bsDefPushButton    = 0x00000001

	wmDestroy   = 0x0002
	wmClose     = 0x0010
	wmCommand   = 0x0111
	wmTimer     = 0x0113
	wmDropFiles = 0x0233
	wmApp       = 0x8000
	wmSetFont   = 0x0030
	emSetSel    = 0x00B1
	emReplaceSel = 0x00C2
	wmVScroll   = 0x0115

	bnClicked = 0
	swShow    = 5
	idcArrow  = 32512
	colorBtnFace = 15
	defaultGuiFont = 17
	sbBottom = 7

	pbmSetPos     = 0x0402
	pbmSetMarquee = 0x040A
	pbmSetRange32 = 0x0406
	pbsMarquee    = 0x0008
	iccProgress   = 0x0020

	ofnFileMustExist = 0x00001000
	ofnPathMustExist = 0x00000800
	ofnNoChangeDir   = 0x00000008
	ofnExplorer      = 0x00080000

	idRomPath = 1001
	idBrowse  = 1002
	idBuild   = 1003
	idPlay    = 1004
	idLog     = 1005
	idStatus  = 1006
	idProgress = 1007
	idElapsed = 1008
	idDropHint = 1009

	timerUI = 1
)

type winPoint struct {
	X, Y int32
}

type winMSG struct {
	HWnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       winPoint
	LPrivate uint32
}

type wndClassExW struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSmall  uintptr
}

type initCommonControlsEx struct {
	Size uint32
	ICC  uint32
}

type openFileNameW struct {
	Size              uint32
	Owner             uintptr
	Instance          uintptr
	Filter            *uint16
	CustomFilter      *uint16
	MaxCustFilter     uint32
	FilterIndex       uint32
	File              *uint16
	MaxFile           uint32
	FileTitle         *uint16
	MaxFileTitle      uint32
	InitialDir        *uint16
	Title             *uint16
	Flags             uint32
	FileOffset        uint16
	FileExtension     uint16
	DefaultExtension *uint16
	CustData          uintptr
	Hook              uintptr
	TemplateName      *uint16
	Reserved          uintptr
	Reserved2         uint32
	FlagsEx           uint32
}

type uiEvent struct {
	kind     string
	text     string
	err      error
	progress int
	exitCode int
}

type uiState struct {
	window      uintptr
	pathEdit    uintptr
	browseBtn   uintptr
	buildBtn    uintptr
	playBtn     uintptr
	logEdit     uintptr
	statusText  uintptr
	progress    uintptr
	elapsedText uintptr
	dropHint    uintptr
	font        uintptr

	exePath    string
	root       string
	supportDir string
	gameDir      string
	romPath      string
	buildLogPath string

	building bool
	started  time.Time
	events   chan uiEvent
}

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	gdi32 = syscall.NewLazyDLL("gdi32.dll")

	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW = user32.NewProc("CreateWindowExW")
	procDefWindowProcW = user32.NewProc("DefWindowProcW")
	procShowWindow = user32.NewProc("ShowWindow")
	procUpdateWindow = user32.NewProc("UpdateWindow")
	procGetMessageW = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procPostQuitMessage = user32.NewProc("PostQuitMessage")
	procSetTimer = user32.NewProc("SetTimer")
	procKillTimer = user32.NewProc("KillTimer")
	procSetWindowTextW = user32.NewProc("SetWindowTextW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW = user32.NewProc("GetWindowTextW")
	procSendMessageW = user32.NewProc("SendMessageW")
	procEnableWindow = user32.NewProc("EnableWindow")
	procDestroyWindow = user32.NewProc("DestroyWindow")
	procGetStockObject = gdi32.NewProc("GetStockObject")
	procLoadCursorW = user32.NewProc("LoadCursorW")
	procMessageBoxW = user32.NewProc("MessageBoxW")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	procDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	procDragQueryFileW = shell32.NewProc("DragQueryFileW")
	procDragFinish = shell32.NewProc("DragFinish")
	procInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
)

var (
	activeUI *uiState
	startupLogPath string
	wndProcCallback = syscall.NewCallback(windowProc)
)

func runGUI() {
	defer func() {
		if recovered := recover(); recovered != nil {
			diagnosticLog("PANIC in runGUI: %v\\n%s", recovered, debug.Stack())
			guiError(fmt.Sprintf("The graphical interface failed during startup:\\n\\n%v\\n\\nDiagnostic log: %s", recovered, startupLogPath))
		}
	}()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	state := &uiState{events: make(chan uiEvent, 512)}
	activeUI = state
	if exe, err := os.Executable(); err == nil {
		startupLogPath = filepath.Join(filepath.Dir(exe), "NSMB-DS-Remastered-startup.log")
		_ = os.WriteFile(startupLogPath, nil, 0644)
	}
	diagnosticLog("runGUI entered")

	exePath, err := os.Executable()
	if err != nil {
		guiError("Could not determine the application path: " + err.Error())
		return
	}
	state.exePath = exePath
	diagnosticLog("executable: %s", exePath)
	state.root, state.supportDir, err = findSourceAndSupport(filepath.Dir(exePath))
	state.gameDir = filepath.Join(filepath.Dir(exePath), "game_data")
	diagnosticLog("source root: %s", state.root)
	diagnosticLog("support directory: %s", state.supportDir)
	diagnosticLog("game data directory: %s", state.gameDir)
	controls := initCommonControlsEx{Size: uint32(unsafe.Sizeof(initCommonControlsEx{})), ICC: iccProgress}
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&controls)))
	diagnosticLog("common controls initialized")

	className, _ := syscall.UTF16PtrFromString("NSMBDSRemasteredBuilderWindow")
	windowTitle, _ := syscall.UTF16PtrFromString("New Super Mario Bros. DS — Remastered Builder")
	instance, _, _ := procGetModuleHandleW.Call(0)
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		Size:       uint32(unsafe.Sizeof(wndClassExW{})),
		Style:      0x0002 | 0x0001,
		WndProc:    wndProcCallback,
		Instance:   instance,
		Cursor:     cursor,
		Background: colorBtnFace + 1,
		ClassName:  className,
	}
	diagnosticLog("registering main window class")
	atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 && callErr != syscall.Errno(0) {
		guiError("Could not register the application window: " + callErr.Error())
		return
	}

	diagnosticLog("window class registered: atom=%d", atom)
	windowStyle := uintptr(wsOverlappedWindow &^ 0x00010000) // no maximize
	hwnd, _, callErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowTitle)),
		windowStyle,
		0x80000000, 0x80000000, 760, 600,
		0, 0, instance, 0,
	)
	if hwnd == 0 {
		diagnosticLog("CreateWindowExW failed: %v", callErr)
		guiError("Could not create the application window: " + callErr.Error())
		return
	}
	state.window = hwnd
	diagnosticLog("main window created: hwnd=%#x", hwnd)
	createControls(state)
	diagnosticLog("child controls created")
	procDragAcceptFiles.Call(hwnd, 1)
	procSetTimer.Call(hwnd, timerUI, 200, 0)
	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)
	diagnosticLog("main window shown")

	var message winMSG
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}
	activeUI = nil
}

func createControls(s *uiState) {
	s.font, _, _ = procGetStockObject.Call(defaultGuiFont)
	create := func(class, text string, style, exStyle uintptr, x, y, width, height, id int) uintptr {
		classPtr, _ := syscall.UTF16PtrFromString(class)
		textPtr, _ := syscall.UTF16PtrFromString(text)
		hwnd, _, _ := procCreateWindowExW.Call(
			exStyle,
			uintptr(unsafe.Pointer(classPtr)),
			uintptr(unsafe.Pointer(textPtr)),
			wsChild|wsVisible|style,
			uintptr(x), uintptr(y), uintptr(width), uintptr(height),
			s.window, uintptr(id), 0, 0,
		)
		if hwnd != 0 && s.font != 0 {
			procSendMessageW.Call(hwnd, wmSetFont, s.font, 1)
		}
		return hwnd
	}

	create("STATIC", "NEW SUPER MARIO BROS. DS", 0, 0, 28, 22, 680, 28, 0)
	create("STATIC", "REMASTERED  •  WINDOWS BUILD", 0, 0, 28, 50, 680, 22, 0)
	create("STATIC", "Select your clean USA A2DE ROM, or drag the .nds file into this window.", 0, 0, 28, 92, 680, 24, 0)

	s.pathEdit = create("EDIT", "", esAutoHScroll|wsBorder|wsTabStop, wsExClientEdge, 28, 126, 540, 30, idRomPath)
	s.browseBtn = create("BUTTON", "Browse…", bsPushButton|wsTabStop, 0, 580, 126, 130, 30, idBrowse)
	s.dropHint = create("STATIC", "Drop ROM here  •  USA A2DE revision 0  •  32 MiB", 0, 0, 28, 165, 680, 24, idDropHint)

	s.buildBtn = create("BUTTON", "Build", bsDefPushButton|wsTabStop, 0, 28, 205, 150, 38, idBuild)
	s.playBtn = create("BUTTON", "Play", bsPushButton|wsTabStop, 0, 190, 205, 150, 38, idPlay)
	s.statusText = create("STATIC", "Checking local build…", 0, 0, 360, 211, 350, 22, idStatus)
	s.elapsedText = create("STATIC", "Elapsed: 00:00", 0, 0, 28, 258, 170, 20, idElapsed)
	s.progress = create("msctls_progress32", "", 0, 0, 28, 283, 682, 20, idProgress)
	procSendMessageW.Call(s.progress, pbmSetRange32, 0, 100)

	create("STATIC", "BUILD OUTPUT", 0, 0, 28, 324, 680, 20, 0)
	s.logEdit = create("EDIT", "", esMultiline|esAutoVScroll|esReadOnly|wsVScroll|wsBorder, wsExClientEdge, 28, 348, 682, 170, idLog)

	create("STATIC", "Build log: NSMB-DS-Remastered-build.log  •  Game data: game_data", 0, 0, 28, 535, 680, 20, 0)

	procEnableWindow.Call(s.playBtn, 0)

	if gameExe, _ := findGameInDirectory(s.gameDir); gameExe != "" {
		setStatus(s, "Game data found — ready to play")
		procEnableWindow.Call(s.playBtn, 1)
		appendLog(s, "Existing native game data detected in "+s.gameDir)
	}
	if s.root == "" {
		if gameExe, _ := findGameInDirectory(s.gameDir); gameExe == "" {
			setStatus(s, "Build support package missing")
			appendLog(s, "This folder has no Support\\source build environment.")
			appendLog(s, "Extract the complete release ZIP, including the Support folder, beside this EXE.")
		}
		procEnableWindow.Call(s.buildBtn, 0)
	} else {
		appendLog(s, "Source checkout: "+s.root)
		if s.supportDir != "" {
			if err := validateBundledSupport(s.supportDir); err != nil {
				setStatus(s, "Build support package incomplete")
				procEnableWindow.Call(s.buildBtn, 0)
				appendLog(s, "The portable Support folder is incomplete: "+err.Error())
			} else {
				appendLog(s, "Bundled source, UCRT64/SDL3 toolchain and Python runtime detected.")
			}
		} else {
			appendLog(s, "Using source checkout and locally installed MSYS2/Python tools.")
		}
		if gameExe, _ := findGameInDirectory(s.gameDir); gameExe == "" {
			if s.supportDir == "" || validateBundledSupport(s.supportDir) == nil {
				setStatus(s, "Ready — select your ROM and choose Build")
			}
			appendLog(s, "First launch: select your clean USA A2DE revision 0 ROM and choose Build.")
			if s.supportDir == "" {
				appendLog(s, "Local build prerequisites: MSYS2 UCRT64, CMake, Ninja, SDL3 and Python 3.11+ with ndspy.")
			}
		}
	}
}

func windowProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) (result uintptr) {
	defer func() {
		if recovered := recover(); recovered != nil {
			diagnosticLog("PANIC in windowProc message=%#x: %v\\n%s", msg, recovered, debug.Stack())
			result = 0
		}
	}()
	s := activeUI
	switch msg {
	case wmCommand:
		id := int(wParam & 0xffff)
		notify := int((wParam >> 16) & 0xffff)
		if notify != bnClicked || s == nil {
			break
		}
		switch id {
		case idBrowse:
			browseROM(s)
			return 0
		case idBuild:
			startBuild(s)
			return 0
		case idPlay:
			startPlay(s)
			return 0
		}
	case wmDropFiles:
		if s != nil {
			handleDrop(s, wParam)
			return 0
		}
	case wmTimer:
		if s != nil {
			drainEvents(s)
			updateElapsed(s)
			return 0
		}
	case wmClose:
		procKillTimer.Call(hwnd, timerUI)
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func browseROM(s *uiState) {
	filter := multiString("Nintendo DS ROM (*.nds)", "*.nds", "All files (*.*)", "*.*")
	title, _ := syscall.UTF16PtrFromString("Select your clean New Super Mario Bros. DS ROM")
	buffer := make([]uint16, 32768)
	ofn := openFileNameW{
		Size:       uint32(unsafe.Sizeof(openFileNameW{})),
		Owner:      s.window,
		Filter:     &filter[0],
		FilterIndex: 1,
		File:       &buffer[0],
		MaxFile:    uint32(len(buffer)),
		Title:      title,
		Flags:      ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnExplorer,
	}
	ok, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(buffer)
	runtime.KeepAlive(filter)
	if ok != 0 {
		setROMPath(s, syscall.UTF16ToString(buffer))
	}
}

func handleDrop(s *uiState, drop uintptr) {
	const allFiles = 0xffffffff
	count, _, _ := procDragQueryFileW.Call(drop, allFiles, 0, 0)
	if count > 0 {
		length, _, _ := procDragQueryFileW.Call(drop, 0, 0, 0)
		buffer := make([]uint16, length+1)
		procDragQueryFileW.Call(drop, 0, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
		setROMPath(s, syscall.UTF16ToString(buffer))
	}
	procDragFinish.Call(drop)
}

func setROMPath(s *uiState, path string) {
	s.romPath = strings.TrimSpace(path)
	ptr, _ := syscall.UTF16PtrFromString(s.romPath)
	procSetWindowTextW.Call(s.pathEdit, uintptr(unsafe.Pointer(ptr)))
}

func startBuild(s *uiState) {
	if s.building {
		return
	}
	path := readControlText(s.pathEdit)
	if path == "" {
		guiMessage(s.window, "Select a ROM first, using Browse or drag-and-drop.", "ROM required", 0x30)
		return
	}
	path, _ = filepath.Abs(path)
	if err := verifyROM(path); err != nil {
		guiMessage(s.window, "The selected ROM is not the required clean USA A2DE revision 0 image.\n\n"+err.Error(), "ROM validation failed", 0x10)
		setStatus(s, "ROM validation failed")
		appendLog(s, "ROM validation failed: "+err.Error())
		return
	}
	s.romPath = path
	root := s.root
	if root == "" {
		guiMessage(s.window, "The build support files are missing. Extract the complete release ZIP, including Support\\source and Support\\msys64, beside this EXE.", "Build support missing", 0x10)
		return
	}
	s.gameDir = filepath.Join(filepath.Dir(s.exePath), "game_data")
	if _, err := os.Stat(s.gameDir); err == nil {
		guiMessage(s.window, "Game data already exists. Use Play, or remove game_data beside this EXE before rebuilding.", "Build already exists", 0x30)
		if gameExe, _ := findGameInDirectory(s.gameDir); gameExe != "" {
			procEnableWindow.Call(s.playBtn, 1)
		}
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		guiMessage(s.window, "Cannot inspect the game data folder: "+err.Error(), "Build error", 0x10)
		return
	}

	powershell, err := findPowerShell()
	if err != nil {
		guiMessage(s.window, err.Error(), "PowerShell unavailable", 0x10)
		return
	}
	s.buildLogPath = filepath.Join(filepath.Dir(s.exePath), "NSMB-DS-Remastered-build.log")
	if err := os.WriteFile(s.buildLogPath, nil, 0644); err != nil {
		guiMessage(s.window, "Cannot create the build log file: "+err.Error(), "Build error", 0x10)
		return
	}
	s.building = true
	s.started = time.Now()
	procEnableWindow.Call(s.buildBtn, 0)
	procEnableWindow.Call(s.playBtn, 0)
	procEnableWindow.Call(s.browseBtn, 0)
	setProgress(s, 1)
	setStatus(s, "Starting native build…")
	setElapsed(s, "Elapsed: 00:00")
	appendLog(s, "")
	appendLog(s, "ROM verified: "+path)
	appendLog(s, "Build log: "+s.buildLogPath)
	appendLog(s, "Starting the native build. Build phases and compiler output will appear below.")

	go buildInBackground(s, powershell, root, path, s.buildLogPath)
}

func buildInBackground(s *uiState, powershell, root, rom, logPath string) {
	cmd := exec.Command(powershell,
		"-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass",
		"-File", filepath.Join(root, "tools", "build_windows.ps1"),
		"-RomPath", rom,
		"-OutputDirectory", s.gameDir,
		"-LogPath", logPath,
		"-NoLaunch",
	)
	cmd.Dir = root
	cmd.Env = builderEnvironment(os.Environ(), s.supportDir)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		s.events <- uiEvent{kind: "done", err: err}
		return
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		s.events <- uiEvent{kind: "done", err: err}
		return
	}
	if err := cmd.Start(); err != nil {
		s.events <- uiEvent{kind: "done", err: err}
		return
	}

	stopTail := make(chan struct{})
	tailDone := make(chan struct{})
	go tailBuildLog(s, logPath, stopTail, tailDone)

	var readers sync.WaitGroup
	readPipe := func(reader io.Reader, forward bool) {
		defer readers.Done()
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 4096), 2*1024*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if forward && line != "" {
				s.events <- uiEvent{kind: "log", text: line}
			}
		}
		if err := scanner.Err(); err != nil {
			s.events <- uiEvent{kind: "log", text: "Output reader warning: " + err.Error()}
		}
	}
	readers.Add(2)
	go readPipe(stdout, false) // The build log file is the authoritative live output.
	go readPipe(stderr, true)  // Preserve PowerShell terminating errors as a fallback.
	readers.Wait()
	err = cmd.Wait()
	close(stopTail)
	<-tailDone
	s.events <- uiEvent{kind: "done", err: err}
}

func tailBuildLog(s *uiState, path string, stop <-chan struct{}, finished chan<- struct{}) {
	defer close(finished)
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	var offset int64
	pending := ""
	readNew := func(final bool) {
		file, err := os.Open(path)
		if err != nil {
			return
		}
		defer file.Close()
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return
		}
		chunk, err := io.ReadAll(file)
		if err != nil || len(chunk) == 0 {
			return
		}
		offset += int64(len(chunk))
		combined := pending + string(chunk)
		lines := strings.Split(combined, "\n")
		if final {
			pending = ""
		} else {
			pending = lines[len(lines)-1]
			lines = lines[:len(lines)-1]
		}
		for _, raw := range lines {
			line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
			if line == "" {
				continue
			}
			if event, ok := parseBuildLogLine(line); ok {
				s.events <- uiEvent{kind: event.kind, text: event.text, progress: event.progress}
			}
		}
	}
	for {
		readNew(false)
		select {
		case <-stop:
			readNew(true)
			return
		case <-ticker.C:
		}
	}
}

func drainEvents(s *uiState) {
	for {
		select {
		case event := <-s.events:
			switch event.kind {
			case "log":
				appendLog(s, event.text)
			case "progress":
				setProgress(s, event.progress)
				setStatus(s, fmt.Sprintf("%s (%d%%)", event.text, event.progress))
			case "playdone":
				if event.err != nil || event.exitCode != 0 {
					setStatus(s, fmt.Sprintf("Game launcher exited (code %d)", event.exitCode))
					appendLog(s, fmt.Sprintf("GAME PROCESS EXITED: code %d; %v", event.exitCode, event.err))
					if logText, readErr := os.ReadFile(event.text); readErr == nil {
						lines := strings.Split(strings.TrimSpace(string(logText)), "\\n")
						start := 0
						if len(lines) > 30 { start = len(lines) - 30 }
						appendLog(s, "--- runtime log (last 30 lines) ---")
						for _, line := range lines[start:] {
							line = strings.TrimSpace(strings.TrimSuffix(line, "\\r"))
							if line != "" { appendLog(s, line) }
						}
					} else {
						appendLog(s, "Runtime log unavailable: "+readErr.Error())
					}
					guiMessage(s.window,
						fmt.Sprintf("The game launcher exited with code %d. The last runtime log lines are shown in Build Output.", event.exitCode),
						"Game launch failed", 0x10)
				} else {
					setStatus(s, "Game launcher closed")
					appendLog(s, "Game launcher exited normally.")
				}
			case "done":
				s.building = false
				procEnableWindow.Call(s.buildBtn, 1)
				procEnableWindow.Call(s.browseBtn, 1)
				if event.err != nil {
					setStatus(s, "Build failed — see output")
					appendLog(s, "BUILD FAILED: "+event.err.Error())
					setProgress(s, 0)
					guiMessage(s.window, "The build failed. Details are shown in the Build Output area.", "Build failed", 0x10)
				} else if gameExe, _ := findGameInDirectory(s.gameDir); gameExe != "" {
					setStatus(s, "Build complete — ready to play")
					appendLog(s, "BUILD COMPLETE. Select Play to start the game.")
					setProgress(s, 100)
					procEnableWindow.Call(s.playBtn, 1)
				} else {
					setStatus(s, "Build finished, but game launcher is missing")
					appendLog(s, "Expected game launcher was not found in "+s.gameDir)
					setProgress(s, 0)
					guiMessage(s.window, "The build command returned successfully, but the game launcher was not found. See Build Output.", "Incomplete build", 0x10)
				}
			}
		default:
			return
		}
	}
}

func updateElapsed(s *uiState) {
	if s.building {
		setElapsed(s, "Elapsed: "+formatElapsed(time.Since(s.started)))
	}
}

func formatElapsed(value time.Duration) string {
	total := int(value.Seconds())
	return fmt.Sprintf("%02d:%02d:%02d", total/3600, (total%3600)/60, total%60)
}

func startPlay(s *uiState) {
	gameExe, gameDir := findGameInDirectory(s.gameDir)
	if gameExe == "" {
		guiMessage(s.window, "Build the game first.", "Game not built", 0x30)
		return
	}
	cmd := exec.Command(gameExe)
	cmd.Dir = gameDir
	if err := cmd.Start(); err != nil {
		guiMessage(s.window, "Could not start the game:\n"+err.Error(), "Launch failed", 0x10)
		return
	}
	runtimeLog := filepath.Join(gameDir, "NSMB-DS-Remastered-runtime.log")
	setStatus(s, "Game process started — waiting for launcher")
	appendLog(s, "Started "+gameExe)
	appendLog(s, "Runtime diagnostics: "+runtimeLog)
	// Start only confirms process creation. Wait asynchronously so that a
	// launcher/runner which exits immediately is not reported as a successful
	// game launch, and surface its exit code plus the runtime log to the user.
	go func() {
		err := cmd.Wait()
		exitCode := -1
		if cmd.ProcessState != nil {
			exitCode = cmd.ProcessState.ExitCode()
		}
		s.events <- uiEvent{kind: "playdone", err: err, exitCode: exitCode, text: runtimeLog}
	}()
}

func readControlText(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	buffer := make([]uint16, length+1)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	return syscall.UTF16ToString(buffer)
}

func appendLog(s *uiState, line string) {
	text := line + "\r\n"
	ptr, _ := syscall.UTF16PtrFromString(text)
	procSendMessageW.Call(s.logEdit, emSetSel, ^uintptr(0), ^uintptr(0))
	procSendMessageW.Call(s.logEdit, emReplaceSel, 0, uintptr(unsafe.Pointer(ptr)))
	procSendMessageW.Call(s.logEdit, wmVScroll, sbBottom, 0)
}

func setStatus(s *uiState, text string) {
	setControlText(s.statusText, text)
}

func setElapsed(s *uiState, text string) {
	setControlText(s.elapsedText, text)
}

func setControlText(hwnd uintptr, text string) {
	ptr, _ := syscall.UTF16PtrFromString(text)
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(ptr)))
}

func setProgress(s *uiState, position int) {
	procSendMessageW.Call(s.progress, pbmSetPos, uintptr(position), 0)
}

func guiMessage(owner uintptr, message, title string, flags uintptr) {
	messagePtr, _ := syscall.UTF16PtrFromString(message)
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	procMessageBoxW.Call(owner, uintptr(unsafe.Pointer(messagePtr)), uintptr(unsafe.Pointer(titlePtr)), flags)
}

func guiError(message string) {
	guiMessage(0, message, "NSMB DS Remastered Builder", 0x10)
}

func multiString(parts ...string) []uint16 {
	var value []uint16
	for _, part := range parts {
		value = append(value, utf16.Encode([]rune(part))...)
		value = append(value, 0)
	}
	return append(value, 0)
}

func diagnosticLog(format string, args ...any) {
	if startupLogPath == "" {
		return
	}
	file, err := os.OpenFile(startupLogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = fmt.Fprintf(file, time.Now().Format(time.RFC3339Nano)+" "+format+"\\n", args...)
}
