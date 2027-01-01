package contextmap

// Uses is the map of Meridian's parts that chapter 11 drew, as a table. The part on the
// left may import the parts on the right, and nothing else of ours. The arrows go one
// way, so there is no circle in it.
//
// cmd/ isn't in here. The programs know every part, because they join them.
//
// A new line is a decision. Make it with the people on both sides of the arrow.
var Uses = map[string][]string{
	"disputes":         {"failure", "money", "rulebook"},
	"disputes/httpapi": {"api"},                                // our open house: the contract is the language
	"network":          {"failure"},                            // a translator; cmd/ carries its news to the disputes
	"ledger":           {"money"},                              // partners: the disputes don't know the books, nor the books the disputes
	"notify":           {"money"},                              // it's told what a letter needs, in its own words
	"board":            {"migrate"},                            // a copy of what others say, for our staff to look at
	"chase":            {"inbox", "migrate"},                   // follows each round, and only says what has to be done
	"statements":       {"files", "migrate", "money", "paper"}, // documents for merchants; it knows no dispute, only lines of text
	"tax":              {"failure"},                            // a translator for somebody else's service, like the network
	"quotes":           {"migrate", "money"},                   // prices that we've promised until a certain day
	"sourced":          {"disputes", "money"},                  // event-sourced comparison of chapter 24; not wired into the running program

	"rulebook": {}, // the card network's rules, as data

	"money":   {}, // the kernel that they share, and it has to stay small
	"failure": {}, // the kinds of errors, for the same reason
}

// Shared are tables that no part owns. This is where everybody notes which of their
// migrations have run.
var Shared = []string{"schema_migrations"}
