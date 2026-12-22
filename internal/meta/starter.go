package meta

import (
	"encoding/json"
	"strconv"
)

// The built-in fields. The core gives some of them special handling (a name is split into first and
// last for sorting, links are compared by LinkedIn profile, and so on), so they cannot be removed.
// Their labels can be changed freely.
const (
	FieldName         = "name"
	FieldEmails       = "emails"
	FieldCompany      = "company"
	FieldRole         = "role"
	FieldLocation     = "location"
	FieldChatHandle   = "chat_handle"
	FieldLinks        = "links"
	FieldOtherEmails  = "other_emails"
	FieldStaffGroup   = "staff_group"
	FieldEvidence     = "evidence"
	FieldMergeNotes   = "merge_notes"
	FieldEvidenceLvl  = "evidence_level"
	FieldOnLinkedIn   = "on_linkedin"
	FieldLIConnected  = "linkedin_connected_on"
	FieldLIHeadline   = "linkedin_headline"
	FieldLIAbout      = "linkedin_about"
	FieldPhones       = "phones"
	FieldCloseness    = "closeness"
	FieldStatus       = "status"
	FieldChannels     = "channels"
	FieldNote         = "note"
	SourceLinkedInKey = "linkedin" // the key of the LinkedIn choice in the source list
)

// SystemFieldKeys lists the built-in fields.
var SystemFieldKeys = []string{
	FieldName, FieldEmails, FieldCompany, FieldRole, FieldLocation, FieldChatHandle, FieldLinks,
	FieldOtherEmails, FieldStaffGroup, FieldEvidence, FieldMergeNotes, FieldEvidenceLvl,
	FieldOnLinkedIn, FieldLIConnected, FieldLIHeadline, FieldLIAbout,
	FieldCloseness, FieldStatus, FieldChannels, FieldNote,
}

// Setting keys.
const (
	SettingTitle          = "title"
	SettingDescription    = "description"
	SettingOwnerName      = "owner_name"
	SettingNewsletterName = "newsletter_name"
	SettingSignupURL      = "signup_url"
	SettingInviteTemplate = "invite_template"
	SettingPageSize       = "list_page_size"
	SettingColdDays       = "cold_after_days" // how long with nothing logged before someone is "going cold"
	SettingMeaningURL     = "meaning_url"     // where the model for meaning-based search listens, on this computer
	SettingMeaningModel   = "meaning_model"   // its name; empty means meaning-based search is off
	SettingRemoteOn       = "remote_on"       // "1" when the remote door is switched on (ADR-007)
	SettingRemoteAddress  = "remote_address"  // the public address the owner's tunnel gives this computer
)

func opts(items ...Option) []Option {
	for i := range items {
		items[i].Rank = i
		items[i].Active = true
	}
	return items
}

func flags(names ...string) map[string]any {
	m := map[string]any{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

func viaChannel(key string) map[string]any { return map[string]any{KeyChannel: key} }

// Starter returns the metadata a new rolly begins with. It matches the lists the rolodex page had in
// its code, with one difference: the page's own community names are not here. They are data, and they
// arrive with an import.
func Starter() *Meta {
	m := &Meta{Vocabs: map[string]*Vocab{}, Settings: map[string]string{}}
	add := func(key, label string, options []Option) {
		m.Vocabs[key] = &Vocab{Key: key, Label: label, System: true, Options: options}
	}

	add(VocabCloseness, "How close you are", opts(
		Option{Key: "not_rated", Label: "Not rated", Meaning: flags(FlagDefault, FlagUnrated)},
		Option{Key: "never_met", Label: "Never met"},
		Option{Key: "acquaintance", Label: "Acquaintance"},
		Option{Key: "warm", Label: "Warm", Meaning: flags(FlagWarm)},
		Option{Key: "close", Label: "Close", Meaning: flags(FlagWarm)},
		Option{Key: "trusted", Label: "Trusted", Meaning: flags(FlagWarm)},
	))
	add(VocabStatus, "Outreach status", opts(
		Option{Key: "not_contacted", Label: "Not contacted", Meaning: flags(FlagDefault)},
		Option{Key: "note_sent", Label: "Note sent"},
		Option{Key: "replied", Label: "Replied"},
		Option{Key: "invited", Label: "Invited to newsletter", Meaning: flags(FlagBlocksInvite, FlagInvited)},
		Option{Key: "opted_in", Label: "Opted in", Meaning: flags(FlagBlocksInvite, FlagOptedIn)},
		Option{Key: "declined", Label: "Declined", Meaning: flags(FlagBlocksInvite)},
		Option{Key: "do_not_contact", Label: "Do not contact", Meaning: flags(FlagBlocksInvite, FlagNoLookup)},
	))
	add(VocabChannel, "Where you've talked", opts(
		Option{Key: "whatsapp", Label: "WhatsApp"},
		Option{Key: "discord", Label: "Discord"},
		Option{Key: "teams", Label: "Teams"},
		Option{Key: "slack", Label: "Slack"},
		Option{Key: "email", Label: "Email"},
		Option{Key: "call", Label: "Call"},
		Option{Key: "in_person", Label: "In person"},
		Option{Key: "linkedin", Label: "LinkedIn"},
	))
	call := viaChannel("call")
	call[FlagDefault] = true
	intro := flags(FlagInviteLog)
	add(VocabType, "Kind of interaction", opts(
		Option{Key: "call", Label: "Call", Meaning: call},
		Option{Key: "video_call", Label: "Video call", Meaning: viaChannel("call")},
		Option{Key: "meetup", Label: "Meetup", Meaning: viaChannel("in_person")},
		Option{Key: "in_person", Label: "In person", Meaning: viaChannel("in_person")},
		Option{Key: "email", Label: "Email", Meaning: viaChannel("email")},
		Option{Key: "slack_dm", Label: "Slack DM", Meaning: viaChannel("slack")},
		Option{Key: "whatsapp", Label: "WhatsApp", Meaning: viaChannel("whatsapp")},
		Option{Key: "discord", Label: "Discord", Meaning: viaChannel("discord")},
		Option{Key: "teams", Label: "Teams", Meaning: viaChannel("teams")},
		Option{Key: "linkedin", Label: "LinkedIn", Meaning: viaChannel("linkedin")},
		Option{Key: "text", Label: "Text"},
		Option{Key: "event", Label: "Event"},
		Option{Key: "intro", Label: "Intro", Meaning: intro},
		Option{Key: "helped_them", Label: "Helped them", Meaning: flags(FlagYouHelped)},
		Option{Key: "they_helped_me", Label: "They helped me", Meaning: flags(FlagTheyHelped)},
		Option{Key: "other", Label: "Other"},
	))
	add(VocabSource, "Sources", opts(
		Option{Key: SourceLinkedInKey, Label: "LinkedIn connections", Short: "LinkedIn", Meaning: flags(FlagCore)},
	))
	// Ranks here start at 1 and matter: when two people are merged, the lower rank wins.
	add(VocabEvidence, "How you know them", []Option{
		{Key: "interaction_found", Label: "Interaction found", Rank: 1, Active: true, Meaning: flags(FlagKnown)},
		{Key: "active", Label: "Active in community", Rank: 2, Active: true},
		{Key: "roster", Label: "Roster only", Rank: 3, Active: true, Meaning: flags(FlagDefault)},
	})

	field := func(key, label, typ, layer, vocab, onMerge, access string, searchable bool) {
		m.Fields = append(m.Fields, Field{Key: key, Label: label, Type: typ, Layer: layer, VocabKey: vocab,
			OnMerge: onMerge, AgentAccess: access, Searchable: searchable, System: true, Rank: len(m.Fields) + 1, Active: true,
			OnCard: true, Exported: true})
	}
	// The six searchable fields come first, in the order the page searched them.
	field(FieldName, "Name", TypeText, LayerRecord, "", MergeAlias, AccessWrite, true)
	field(FieldEmails, "Emails", TypeEmails, LayerRecord, "", MergeUnion, AccessWrite, true)
	field(FieldCompany, "Company", TypeText, LayerRecord, "", MergeFill, AccessWrite, true)
	field(FieldRole, "Role / headline", TypeText, LayerRecord, "", MergeFill, AccessWrite, true)
	field(FieldLocation, "Location", TypeText, LayerRecord, "", MergeFill, AccessWrite, true)
	field(FieldChatHandle, "Chat handle", TypeText, LayerRecord, "", MergeFill, AccessWrite, true)
	field(FieldLinks, "Links", TypeLinks, LayerRecord, "", MergeUnion, AccessWrite, false)
	field(FieldOtherEmails, "Other emails seen", TypeList, LayerRecord, "", MergeUnion, AccessRead, false)
	field(FieldStaffGroup, "Staff of", TypeText, LayerRecord, "", MergeKeep, AccessRead, false)
	field(FieldEvidence, "How you know them (evidence)", TypeList, LayerRecord, "", MergeUnion, AccessRead, false)
	field(FieldMergeNotes, "Merged from", TypeList, LayerRecord, "", MergeKeep, AccessRead, false)
	field(FieldEvidenceLvl, "Evidence level", TypeChoice, LayerRecord, VocabEvidence, MergeMinRank, AccessRead, false)
	field(FieldOnLinkedIn, "On LinkedIn", TypeBool, LayerRecord, "", MergeFill, AccessRead, false)
	field(FieldLIConnected, "LinkedIn connected on", TypeDate, LayerRecord, "", MergeFill, AccessRead, false)
	field(FieldLIHeadline, "LinkedIn headline", TypeText, LayerRecord, "", MergeFill, AccessRead, false)
	field(FieldLIAbout, "LinkedIn about", TypeLongText, LayerRecord, "", MergeFill, AccessRead, false)
	field(FieldCloseness, "How close you are", TypeChoice, LayerMine, VocabCloseness, MergeKeep, AccessWrite, false)
	field(FieldStatus, "Outreach status", TypeChoice, LayerMine, VocabStatus, MergeKeep, AccessWrite, false)
	field(FieldChannels, "Where you've talked", TypeMultiChoice, LayerMine, VocabChannel, MergeKeep, AccessWrite, false)
	field(FieldNote, "Other notes", TypeLongText, LayerMine, "", MergeKeep, AccessWrite, false)
	field(FieldPhones, "Phone numbers", TypeList, LayerRecord, "", MergeUnion, AccessNone, false)

	view := func(key, label, filter string) {
		m.Views = append(m.Views, View{Key: key, Label: label, Filter: json.RawMessage(filter), Rank: len(m.Views) + 1, System: true, Active: true})
	}
	view("everyone", "Everyone", `{"test":"all"}`)
	view("known", "Known to me", `{"test":"known"}`)
	view("interaction_found", "Interaction found", `{"test":"evidence_level","key":"interaction_found"}`)
	view("active", "Active in community", `{"test":"evidence_level","key":"active"}`)
	view("roster", "Roster only", `{"test":"evidence_level","key":"roster"}`)
	view("logged", "Has interaction notes", `{"test":"has_interaction"}`)
	view("invite_ready", "Newsletter: ready to invite", `{"test":"invite_ready"}`)
	view("invited", "Newsletter: invited", `{"test":"status_flag","flag":"invited"}`)
	view("opted_in", "Newsletter: opted in", `{"test":"status_flag","flag":"opted_in"}`)
	view("warm", "Warm or closer (my rating)", `{"test":"closeness_flag","flag":"counts_as_warm"}`)
	view("marked", "Marked by me", `{"test":"marked"}`)
	view("edited", "Edited by me", `{"test":"edited"}`)
	view("enriched", "Enriched by Hunter", `{"test":"enriched"}`)
	view("duplicates", "Possible duplicates", `{"test":"duplicates"}`)
	view("hidden", "Hidden by me", `{"test":"hidden"}`)

	m.Settings[SettingTitle] = "My rolodex"
	m.Settings[SettingDescription] = "Everyone I know, how I know them, and where we have talked."
	m.Settings[SettingOwnerName] = ""
	m.Settings[SettingNewsletterName] = ""
	m.Settings[SettingSignupURL] = ""
	m.Settings[SettingInviteTemplate] = "Hi {first_name}, it's {owner_name} from {where}. [One personal line{hint}]\n\n" +
		"I'm starting a short letter called {newsletter_name}.\n\nWant in? {signup_url}\n\nNo worries at all if not.\n{owner_name}"
	m.Settings[SettingPageSize] = "200"
	m.Settings[SettingColdDays] = strconv.Itoa(DefaultColdDays)
	m.Settings[SettingMeaningURL] = DefaultMeaningURL
	m.Settings[SettingMeaningModel] = ""
	m.Settings[SettingRemoteOn] = "0"
	m.Settings[SettingRemoteAddress] = ""
	m.Settings[SettingHunterOn] = "0"
	for _, n := range HunterNumbers {
		m.Settings[n.Key] = strconv.Itoa(n.Default)
	}
	return m
}
