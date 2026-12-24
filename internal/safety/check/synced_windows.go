package check

func init() { platformSynced = func(lower string) bool { return lower == "iclouddrive" } }
