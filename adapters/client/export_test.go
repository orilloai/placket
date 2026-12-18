package client

// SetPersisted sets the hook Get calls once a delivery is persisted and before it is returned.
func SetPersisted(f func()) { persisted = f }

// SetReceived sets the hook a fetch calls once the window's reply is in hand, before delivered.jsonl.
func SetReceived(f func()) { received = f }

// SetRecorded sets the hook a fetch calls once delivered.jsonl is written, before kept.jsonl.
func SetRecorded(f func()) { recorded = f }
