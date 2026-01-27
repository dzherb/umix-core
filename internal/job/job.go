package job

type Key string

// Job represents a dispatchable asynchronous task.
// It must be JSON-serializable and provide a stable Key on a zero value.
type Job interface {
	Key() Key
}
