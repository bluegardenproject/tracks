package settings

// GitHub is Settings → GitHub: what Tracks does with @github's events on
// a track's PR (see docs/design/trains.md, "Side tracks and
// GitHub's events"). Each is its default unless set.
type GitHub struct {
	Conflicts     Policy `yaml:"conflicts,omitempty"`
	CIFailed      Policy `yaml:"ci_failed,omitempty"`
	ReviewThreads Policy `yaml:"review_threads,omitempty"`
	// AskBeforeHumanReplies has the PR comments flow show the user its
	// replies to people before posting them; nil means off.
	AskBeforeHumanReplies *bool `yaml:"ask_before_human_replies,omitempty"`
	// IgnoreCommenters are logins, with a trailing * to match any ending,
	// of bots that only report on a PR (CI, scanners, previews) and whose
	// top-level comments and reviews wait for no answer, besides the
	// built-in ones (see internal/remarks).
	IgnoreCommenters []string `yaml:"ignore_commenters,omitempty"`
	// EndOnMerge has Tracks end a side track once its PR merges, when
	// nothing else keeps it open; nil means on.
	EndOnMerge *bool `yaml:"end_on_merge,omitempty"`
	// MergePlans lets Tracks merge PRs in approved merge plans; off by
	// default.
	MergePlans bool `yaml:"merge_plans,omitempty"`
}

// MergesPlans reports whether Tracks may merge PRs in approved merge
// plans. Off by default.
func (g GitHub) MergesPlans() bool { return g.MergePlans }

// EndsOnMerge reports whether Tracks ends a side track once its PR
// merges.
func (g GitHub) EndsOnMerge() bool { return g.EndOnMerge == nil || *g.EndOnMerge }

// AsksBeforeHumanReplies reports whether the PR comments flow asks the
// user before it replies to a person. Off by default. A bot's comments
// never ask.
func (g GitHub) AsksBeforeHumanReplies() bool {
	return g.AskBeforeHumanReplies != nil && *g.AskBeforeHumanReplies
}

// Policy is what happens on an event.
type Policy string

const (
	// PolicyAuto: Tracks tells the track's agent to handle it, and a side
	// track's main track, as information.
	PolicyAuto Policy = "auto"
	// PolicyMain: the main track's agent decides, and may ask the user.
	PolicyMain Policy = "main"
	// PolicyAsk: the main track asks the user.
	PolicyAsk Policy = "ask"
)

// The events a policy is set for.
const (
	EventConflicts     = "conflicts"
	EventCIFailed      = "ci_failed"
	EventReviewThreads = "review_threads"
)

// Policy is the policy for event: its setting, or its default for none
// or one this build doesn't know.
func (g GitHub) Policy(event string) Policy {
	var set, def Policy
	switch event {
	case EventConflicts:
		set, def = g.Conflicts, PolicyAuto
	case EventCIFailed:
		set, def = g.CIFailed, PolicyAuto
	case EventReviewThreads:
		set, def = g.ReviewThreads, PolicyAuto
	default:
		return PolicyMain
	}
	switch set {
	case PolicyAuto, PolicyMain, PolicyAsk:
		return set
	}
	return def
}
