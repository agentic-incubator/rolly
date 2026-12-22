package meta

// Settings for filling gaps with Hunter.io (ADR-008). The key is not a setting.
const (
	SettingHunterOn          = "hunter_on" // "1" when the owner has turned it on
	SettingHunterMaxCredits  = "hunter_max_credits"
	SettingHunterMissDays    = "hunter_miss_days"
	SettingHunterRetries     = "hunter_retries"
	SettingHunterFirstWait   = "hunter_first_wait"
	SettingHunterLongestWait = "hunter_longest_wait"
	SettingHunterTimeout     = "hunter_timeout"
	SettingHunterRate        = "hunter_rate"
	SettingHunterPauseAfter  = "hunter_pause_after"
)

// NumberSetting is a setting that is a whole number within limits.
type NumberSetting struct {
	Key               string
	Default, Min, Max int
	Label, Hint       string
}

// HunterNumbers are Hunter's numbers, in the order the screen shows them.
var HunterNumbers = []NumberSetting{
	{SettingHunterMaxCredits, 50, 1, 10000, "Most credits one run may use", "A run stops here, however many people you picked. A credit is Hunter's unit of payment."},
	{SettingHunterMissDays, 90, 0, 3650, "Ask again about a miss after (days)", "How long rolly waits before asking again about someone Hunter knew nothing about."},
	{SettingHunterRetries, 3, 0, 6, "Retries for one request", "How many more times rolly tries when the network or Hunter is busy."},
	{SettingHunterFirstWait, 2, 1, 30, "First wait (seconds)", "The wait before the first retry. It doubles each time."},
	{SettingHunterLongestWait, 60, 10, 300, "Longest wait (seconds)", "rolly never waits longer than this between tries."},
	{SettingHunterTimeout, 20, 5, 60, "Give up on one request after (seconds)", "How long rolly waits for Hunter to answer."},
	{SettingHunterRate, 5, 1, 10, "Requests a second", "How fast a run asks."},
	{SettingHunterPauseAfter, 5, 2, 20, "Pause a run after this many failures in a row", "Counted in people. A paused run keeps its place."},
}
