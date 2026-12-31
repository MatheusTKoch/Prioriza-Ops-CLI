package runner

import "sync"

// AdminChecker reports whether the process has Administrator privileges.
type AdminChecker interface {
	IsAdmin() bool
}

type osAdminChecker struct{}

func (osAdminChecker) IsAdmin() bool {
	return isAdminOS()
}

var (
	adminMu      sync.RWMutex
	adminChecker AdminChecker = osAdminChecker{}
)

// IsAdmin reports whether the current process is running as Administrator.
func IsAdmin() bool {
	adminMu.RLock()
	checker := adminChecker
	adminMu.RUnlock()
	return checker.IsAdmin()
}

// SetAdminChecker replaces the admin detector. Tests can inject a fake.
func SetAdminChecker(checker AdminChecker) {
	adminMu.Lock()
	defer adminMu.Unlock()
	if checker == nil {
		adminChecker = osAdminChecker{}
		return
	}
	adminChecker = checker
}
