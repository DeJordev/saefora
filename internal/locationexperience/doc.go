// Package locationexperience owns the public point consultation: it joins
// the Galicia eligibility of one selected coordinate to the transient hiking
// evaluation of that single point. The root package holds the shared request,
// result and error types and the ports its use cases consume; each use case
// lives in a direct subpackage.
//
// A consultation is ephemeral. It registers no forecast target, creates no
// archive entry and keeps no personal history; only forecast-core's existing
// technical point cache may retain data. The selected coordinate is personal
// input: errors never carry it and nothing in this capability logs it.
package locationexperience
