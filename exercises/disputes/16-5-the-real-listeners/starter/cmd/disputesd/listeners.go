package main

import (
	"time"

	"meridian/internal/messaging"
	"meridian/internal/notify"
)

// registerListeners connects Meridian's notify and network listeners to the router.
func registerListeners(router *messaging.Router, letters *notify.Letters, bridge *networkBridge, networkPace time.Duration) {
	// TODO: register "notify" for DisputeOpened, SecondRoundOpened and DisputeDecided,
	// and (when bridge != nil) "network" for PassEvidenceOn with optional Throttle(networkPace).
}

// classifyNotify maps a notify failure to its messaging class.
// Invalid, forbidden and refused errors are permanent; broken/unmarked errors stay temporary.
func classifyNotify(err error) error {
	// TODO: mark permanent failures with messaging.Permanent(err).
	return err
}

// classifyNetwork maps a network pass-on failure to its messaging class.
// network.TryAgain(err) and disputes.ErrNotFound stay temporary; unreadable answers and
// invalid/forbidden/refused errors (including ErrTooLate, ErrRefused, ErrNoEvidence) are permanent.
func classifyNetwork(err error) error {
	// TODO: mark permanent failures with messaging.Permanent(err).
	return err
}
