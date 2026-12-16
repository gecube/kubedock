package types

import "time"

// StatusSnapshot returns the status of the container, read with the status
// lock held (see LockStatus), so it can be stored while a status update
// runs.
func (co *Container) StatusSnapshot() (running, completed, failed bool, exitCode int, finished time.Time) {
	co.statusMu.Lock()
	defer co.statusMu.Unlock()
	return co.Running, co.Completed, co.Failed, co.ExitCode, co.Finished
}
