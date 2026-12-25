//go:build windows

package inputservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/binaryify/MonitorBar/internal/kvm"
)

// Supported is whether this system has the service.
const Supported = true

const (
	serviceName = "MonitorBarInput"
	pipe        = `\\.\pipe\MonitorBar-input`

	// Of SYSTEM, and for whoever is at this computer to use, not to make
	// another instance of. Nobody comes in over the network.
	pipeAccess = "D:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;0x12019b;;;IU)"

	// The key and the program are for administrators only.
	folderAccess = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
)

// saved is what the service knows, written by an administrator.
type saved struct {
	App  string // the MonitorBar.exe it belongs to
	Name string // this computer's
	Peer kvm.Peer
	Settings
}

// folder is where the service lives. It comes from Windows rather than from
// the environment, which the user's programs can change.
func folder() (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	return filepath.Join(dir, "MonitorBar Input"), err
}

// Installed asks Windows, which any user may.
func Installed() bool {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(m)
	name, _ := windows.UTF16PtrFromString(serviceName)
	s, err := windows.OpenService(m, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	windows.CloseServiceHandle(s)
	return true
}

// NewClient controls the installed service.
func NewClient(changed func()) *Client {
	return newClient(func() (net.Conn, error) {
		wait := callTime
		return winio.DialPipe(pipe, &wait)
	}, changed)
}

// Install sets the service up for the computer paired with, as saved in
// MonitorBar's data folder. Windows asks for an administrator's consent.
func Install(dataDir string) error { return elevated("install", dataDir) }

// Uninstall removes it, asking likewise.
func Uninstall() error { return elevated("uninstall") }

// Main runs what follows Flag on the command line, for its exit code.
func Main(args []string) int {
	var err error
	switch {
	case len(args) == 2 && args[0] == "install":
		err = install(args[1])
	case len(args) == 1 && args[0] == "uninstall":
		err = uninstall()
	case len(args) == 1 && args[0] == "run":
		err = svc.Run(serviceName, service{})
	case len(args) == 1 && args[0] == "agent":
		err = agent()
	default:
		err = errors.New("inputservice: unknown command")
	}
	if err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

// MARK: Installing

// elevated runs this program with Flag and args as an administrator.
func elevated(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	line := Flag
	for _, a := range args {
		line += " " + windows.EscapeArg(a)
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	parameters, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return err
	}
	const noCloseProcess = 0x40 // SEE_MASK_NOCLOSEPROCESS
	info := struct {            // SHELLEXECUTEINFOW
		size, mask                        uint32
		window                            uintptr
		verb, file, parameters, directory *uint16
		show                              int32
		instance, list                    uintptr
		class                             *uint16
		classKey                          uintptr
		hotKey                            uint32
		icon                              uintptr
		process                           windows.Handle
	}{mask: noCloseProcess, verb: verb, file: file, parameters: parameters}
	info.size = uint32(unsafe.Sizeof(info))
	execute := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	if ok, _, err := execute.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return err // windows.ERROR_CANCELLED if the user declined
	}
	defer windows.CloseHandle(info.process)
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("inputservice: %s failed", args[0])
	}
	return nil
}

func install(dataDir string) error {
	var settings struct {
		Keyboard struct {
			On      bool     `json:"on"`
			Address string   `json:"address"`
			Peer    kvm.Peer `json:"peer"`
			Swap    bool     `json:"swap"`
		} `json:"keyboard"`
	}
	data, err := os.ReadFile(filepath.Join(dataDir, "settings.json"))
	if err == nil {
		err = json.Unmarshal(data, &settings)
	}
	if err != nil {
		return err
	}
	k := settings.Keyboard
	if k.Peer.ID == "" {
		return errors.New("inputservice: not paired yet")
	}
	key, err := os.ReadFile(filepath.Join(dataDir, kvm.KeyFile))
	if err != nil {
		return err
	}
	app, err := os.Executable()
	if err != nil {
		return err
	}
	program, err := os.ReadFile(app)
	if err != nil {
		return err
	}

	if err := uninstall(); err != nil { // an older one
		return err
	}
	dir, err := folder()
	if err != nil {
		return err
	}
	if err := makeFolder(dir); err != nil {
		return err
	}
	exe := filepath.Join(dir, "MonitorBarInput.exe")
	if err := os.WriteFile(exe, program, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, kvm.KeyFile), key, 0o600); err != nil {
		return err
	}
	name, _ := os.Hostname()
	if err := write(dir, saved{App: app, Name: name, Peer: k.Peer,
		Settings: Settings{On: k.On, Address: k.Address, Swap: k.Swap}}); err != nil {
		return err
	}

	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.CreateService(serviceName, exe, mgr.Config{
		StartType:   mgr.StartAutomatic,
		DisplayName: "MonitorBar Input",
		Description: "Lets the other computer's keyboard and mouse reach the lock screen and windows running as administrator.",
	}, Flag, "run")
	if err != nil {
		return err
	}
	defer s.Close()
	s.SetRecoveryActions([]mgr.RecoveryAction{{Type: mgr.ServiceRestart, Delay: 5 * time.Second}}, 24*60*60)
	return s.Start()
}

// makeFolder makes dir so that nobody else ever could open it.
func makeFolder(dir string) error {
	sd, err := windows.SecurityDescriptorFromString(folderAccess)
	if err != nil {
		return err
	}
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	return windows.CreateDirectory(path, sa)
}

// uninstall is content if there is nothing to remove.
func uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, err := m.OpenService(serviceName); err == nil {
		s.Control(svc.Stop)
		eventually(func() bool { st, err := s.Query(); return err != nil || st.State == svc.Stopped })
		err := s.Delete()
		s.Close()
		if err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
			return err
		}
	} else if !errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return err
	}
	dir, err := folder()
	if err != nil {
		return err
	}
	// The programs take a moment to be gone.
	eventually(func() bool { err = os.RemoveAll(dir); return err == nil })
	return err
}

func eventually(ok func() bool) {
	for deadline := time.Now().Add(10 * time.Second); !ok() && time.Now().Before(deadline); {
		time.Sleep(200 * time.Millisecond)
	}
}

func read(dir string) (s saved, err error) {
	data, err := os.ReadFile(filepath.Join(dir, "service.json"))
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	return s, err
}

func write(dir string, s saved) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "service.json")
	if err := os.WriteFile(path+".new", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// logTo has the log go to a file, which never tells what is typed.
func logTo(dir, name string) {
	path := filepath.Join(dir, name)
	if info, err := os.Stat(path); err == nil && info.Size() > 256<<10 {
		os.Remove(path)
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		log.SetOutput(f)
		windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd())) // for a panic
	}
}

// MARK: The service

type service struct{}

func (service) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	dir, err := folder()
	if err != nil {
		return true, 1
	}
	logTo(dir, "service.log")
	if s, err := read(dir); err == nil {
		if _, err := os.Stat(s.App); errors.Is(err, fs.ErrNotExist) {
			log.Print("MonitorBar is gone, and so is its service")
			retire(dir)
			return false, 0
		}
	}
	job, err := newJob()
	if err != nil {
		log.Print("job: ", err)
		return true, 2
	}
	defer windows.CloseHandle(job) // and the agent with it

	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	const nobody = 0xFFFFFFFF
	var running windows.Handle
	on := uint32(nobody)
	for tick := time.Tick(time.Second); ; {
		session := windows.WTSGetActiveConsoleSessionId()
		if running != 0 {
			event, _ := windows.WaitForSingleObject(running, 0)
			if gone := event == windows.WAIT_OBJECT_0; gone || session != on {
				log.Printf("agent in session %d: gone %v, session %d is in use", on, gone, session)
				windows.TerminateProcess(running, 0)
				windows.WaitForSingleObject(running, 3000)
				windows.CloseHandle(running)
				running = 0
			}
		}
		if running == 0 && session != nobody {
			if running, err = startAgent(session, job); err != nil {
				log.Printf("agent in session %d: %v", session, err)
				running = 0
			}
			on = session
		}
		select {
		case <-tick:
		case r := <-requests:
			switch r.Cmd {
			case svc.Interrogate:
				status <- r.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				return false, 0
			}
		}
	}
}

// retire removes the service of a MonitorBar that was uninstalled, whose
// uninstaller is no administrator. Its files go with the next start.
func retire(dir string) {
	m, err := mgr.Connect()
	if err != nil {
		return
	}
	defer m.Disconnect()
	if s, err := m.OpenService(serviceName); err == nil {
		s.Delete()
		s.Close()
	}
	files, _ := os.ReadDir(dir)
	for _, f := range append(files, nil) {
		path := dir
		if f != nil {
			path = filepath.Join(dir, f.Name())
		}
		p, _ := windows.UTF16PtrFromString(path)
		windows.MoveFileEx(p, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
}

// newJob makes a job that ends its processes along with this one.
func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	return job, err
}

// startAgent runs this program as SYSTEM where a session's user sees it.
func startAgent(session uint32, job windows.Handle) (windows.Handle, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	var own, token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &own); err != nil {
		return 0, err
	}
	defer own.Close()
	if err := windows.DuplicateTokenEx(own, windows.MAXIMUM_ALLOWED, nil, windows.SecurityIdentification, windows.TokenPrimary, &token); err != nil {
		return 0, err
	}
	defer token.Close()
	if err := windows.SetTokenInformation(token, windows.TokenSessionId, (*byte)(unsafe.Pointer(&session)), 4); err != nil {
		return 0, err
	}
	line, err := windows.UTF16PtrFromString(windows.EscapeArg(exe) + " " + Flag + " agent")
	if err != nil {
		return 0, err
	}
	desktop, _ := windows.UTF16PtrFromString(`winsta0\default`)
	si := windows.StartupInfo{Desktop: desktop}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if err := windows.CreateProcessAsUser(token, nil, line, nil, nil, false,
		windows.CREATE_NO_WINDOW|windows.CREATE_SUSPENDED, nil, nil, &si, &pi); err != nil {
		return 0, err
	}
	defer windows.CloseHandle(pi.Thread)
	if err := windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Process)
		return 0, err
	}
	windows.ResumeThread(pi.Thread)
	return pi.Process, nil
}

// MARK: The agent

func agent() error {
	dir, err := folder()
	if err != nil {
		return err
	}
	s, err := read(dir) // which only SYSTEM and administrators can
	if err != nil {
		return err
	}
	logTo(dir, "agent.log")
	id, err := kvm.LoadIdentity(dir)
	if err != nil {
		return err
	}
	r := newRemote(func(set Settings) kvm.Config {
		return kvm.Config{Name: s.Name, Identity: id, Peer: s.Peer, Dial: set.Address, Swap: set.Swap, Fixed: true}
	}, func(set Settings) {
		s.Settings = set
		if err := write(dir, s); err != nil {
			log.Print("settings: ", err)
		}
	})
	e := kvm.NewForService(r.changed)
	r.engine = e
	r.apply(s.Settings, true)
	log.Print("agent started")
	ln, err := winio.ListenPipe(pipe, &winio.PipeConfig{SecurityDescriptor: pipeAccess})
	if err != nil {
		return err
	}
	return r.serve(ln)
}
