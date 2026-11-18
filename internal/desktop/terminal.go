package desktop

import "time"

// Claude is een Claude Code die OpenTerminal startte.
type Claude struct {
	PID int
	// Started is wanneer het proces begon, zoals het besturingssysteem het bijhoudt. Een pid kan
	// na afloop opnieuw uitgedeeld worden; met de starttijd erbij is het proces wel uniek (zie
	// Running).
	Started time.Time
	// Wait keert terug als Claude Code stopt, bijvoorbeeld omdat de gebruiker de terminal sloot.
	Wait func()
}
