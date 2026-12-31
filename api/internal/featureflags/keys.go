package featureflags

type Key struct{ name string }

func (k Key) String() string { return k.name }

func (k Key) MarshalText() ([]byte, error) { return []byte(k.name), nil }

var (
	Accounts                = Key{"accounts"}
	AgencyFeeds             = Key{"agency-rss-feeds"}
	AgencyLossan            = Key{"agency-lossan"}
	AgencySandag            = Key{"agency-sandag"}
	AgencySubmissions       = Key{"agency-submissions"}
	Billing                 = Key{"billing"}
	DirectedPrompts         = Key{"webhook-directed-prompts"}
	WebhookSubscriptions    = Key{"webhook-subscriptions"}
	PlanGranted             = Key{"paid-plan-granted"}
	ScreenAgencies          = Key{"agency-screening"}
	CheckAgencies           = Key{"ingest-check-agencies"}
	AgendaChanges           = Key{"ingest-agenda-changes"}
	DownloadAudio           = Key{"ingest-download-audio"}
	AudioRetention          = Key{"ingest-audio-retention"}
	Transcribe              = Key{"ingest-transcribe"}
	SummarizeAgendas        = Key{"ingest-summarize-agendas"}
	SummarizeTranscripts    = Key{"ingest-summarize-transcripts"}
	WebhookAttemptRetention = Key{"webhook-attempt-retention"}
)
