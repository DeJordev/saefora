package routecatalog

// EditorialState is the private editorial state of one route revision.
// Validation freezes a revision's content: only a draft is edited in place.
type EditorialState string

const (
	// StateDraft is an editable revision that has not passed validation.
	StateDraft EditorialState = "draft"
	// StateValidated is a revision whose content passed validation and is frozen.
	StateValidated EditorialState = "validated"
	// StateApproved is a validated revision approved for later explicit publication.
	StateApproved EditorialState = "approved"
	// StateRejected is a frozen revision that an editor rejected with reasons.
	StateRejected EditorialState = "rejected"
)
