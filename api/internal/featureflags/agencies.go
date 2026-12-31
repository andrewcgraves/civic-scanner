package featureflags

var hiddenAgencies = map[string]Key{
	"lossan": AgencyLossan,
	"sandag": AgencySandag,
}

func AgencyVisibility(slug string) (Key, bool) {
	key, hidden := hiddenAgencies[slug]
	return key, hidden
}
