// Package design defines the flapper API with the Goa DSL.
//
// flapper is named after the flapper (climenole) of Gulliver's Travels: the
// servant of Laputa who strikes his master with a bladder when the master is
// to listen. It lets Claude tap the user on the shoulder: a notification of
// the OS, a banner, a flash of the screen, a sound or a voice.
//
//   - api.go: the API and its server
//   - notify.go: the notify service with its types and MCP tools
package design

import (
	. "goa.design/goa/v3/dsl"
)

var _ = API("flapper", func() {
	Title("flapper API")
	Description("The flapper of Claude: notifications from Claude to the user of this Mac, as a notification of the OS, a banner, a flash of the screen, a sound or a voice.")
	Version("0.1.0")
	Server("flapper", func() {
		Services("notify")
		Host("localhost", func() { URI("http://127.0.0.1:7320") })
	})
})
