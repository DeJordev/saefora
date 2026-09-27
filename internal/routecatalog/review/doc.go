// Package review records the private editorial decisions of route-catalog:
// validating a draft, approving a validated revision and rejecting a draft or
// validated revision. Each successful decision is audited with its actor,
// time, transition and content digest. Validation freezes content, approval
// never publishes, and blocked or conflicting requests change nothing.
package review
