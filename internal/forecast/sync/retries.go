package sync

// RetryCounter reports how many provider attempts have been retried so far.
// The value only grows; the coordinator reports the difference between the
// start and the end of a job.
type RetryCounter interface {
	Retries() int64
}

func (c *SyncCoordinator) providerRetries() int64 {
	if c.Retries == nil {
		return 0
	}
	return c.Retries.Retries()
}
