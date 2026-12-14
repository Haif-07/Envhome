package desktop

import "time"

const historySaveInterval = 2 * time.Minute

func stopTimer(timer *time.Timer) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
}

func resetTimer(timer *time.Timer, interval time.Duration) {
	stopTimer(timer)
	timer.Reset(interval)
}

func (a *App) energyInterval() time.Duration {
	if a.systemVisible.Load() || a.menuVisible.Load() {
		return 3 * time.Second
	}
	return 10 * time.Second
}
