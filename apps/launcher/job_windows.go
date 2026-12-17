//go:build windows

package main

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// launcherJob is the Job Object every `dfcli web` child is assigned to.
//
// It is the crash backstop, not the normal shutdown path: with
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE, Windows terminates every process still
// in the job when the last handle closes, which happens if the launcher is
// killed or crashes. A graceful exit stops the children first (see
// stopAllChildren) and then closes the handle, so the backstop has nothing to
// do. Unit coverage is limited to compilation and the manual smoke test; the
// Windows-only syscall path cannot run on Linux CI.
var launcherJob windows.Handle

func initLauncherJob() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("CreateJobObject: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return fmt.Errorf("SetInformationJobObject: %w", err)
	}
	launcherJob = job
	return nil
}

// assignToLauncherJob puts a freshly started child into the launcher's Job
// Object. The process is opened with exactly the rights AssignProcessToJobObject
// requires instead of PROCESS_ALL_ACCESS, which can be denied.
func assignToLauncherJob(process *os.Process) error {
	if launcherJob == 0 {
		return nil
	}
	handle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false,
		uint32(process.Pid),
	)
	if err != nil {
		return fmt.Errorf("OpenProcess(%d): %w", process.Pid, err)
	}
	defer windows.CloseHandle(handle)
	if err := windows.AssignProcessToJobObject(launcherJob, handle); err != nil {
		return fmt.Errorf("AssignProcessToJobObject: %w", err)
	}
	return nil
}

// closeLauncherJob releases the handle. With KILL_ON_JOB_CLOSE this terminates
// any remaining child; callers stop children gracefully first on purpose.
func closeLauncherJob() {
	if launcherJob != 0 {
		_ = windows.CloseHandle(launcherJob)
		launcherJob = 0
	}
}
