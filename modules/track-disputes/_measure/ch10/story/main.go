// Story lets D-17 live through both of its rounds, with the finished rules and a clock of
// its own. Then it asks the rule book about the same day three times.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/rulebook"
)

func main() {
	log.SetFlags(0)
	var now time.Time
	at := func(text string) time.Time {
		t, err := time.Parse(time.DateTime, "2027-"+text+":00")
		check(err)
		return t
	}
	ctx, staff := context.Background(), disputes.Caller{Staff: true}
	service := disputes.NewService(memstore.New(), func() time.Time { return now })
	show := func(what string, d disputes.Dispute, err error) {
		check(err)
		fmt.Printf("%-26s %-14s round %d  merchant until %s  network until %s\n", now.Format("2 January")+", "+what, d.Status(), d.Round(), d.EvidenceDueAt().Format("02 Jan 15:04"), d.AnswerBy().Format("02 Jan 15:04"))
	}
	details := disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}

	now = at("03-01 09:00")
	d, err := service.Open(ctx, staff, details)
	show("opened", d, err)
	id := d.ID()
	now = at("03-05 11:00")
	d, err = service.SendEvidence(ctx, staff, id, "courier record")
	show("evidence", d, err)
	now = at("03-24 10:00")
	d, err = service.RecordOutcome(ctx, staff, id, "won")
	show("won", d, err)
	now = at("04-02 09:00")
	d, err = service.OpenSecondRound(ctx, staff, id, now)
	show("second round", d, err)
	fmt.Printf("%27sits rules are those from %s; those of today are from %s\n", "", d.RulesFrom(), edition(now).Name())
	now = at("04-06 10:00")
	d, err = service.SendEvidence(ctx, staff, id, "a letter from the courier")
	show("evidence", d, err)
	now = at("04-28 09:00")
	d, err = service.RecordOutcome(ctx, staff, id, "lost")
	show("lost", d, err)
	first, _ := d.FirstRound()
	fmt.Printf("%27sround 1: %q, round 2: %q\n", "", first.Evidence, d.Evidence())
	_, err = service.OpenSecondRound(ctx, staff, id, at("04-28 08:00"))
	fmt.Printf("%27sone more round: %v\n", "", err)

	fmt.Println("\nBy the rules of 2 April, D-17's second round would have ended here:")
	rules := edition(at("04-02 09:00")).Rules["goods_not_received"]
	answer := rulebook.Deadline(at("04-02 09:00"), rules.SecondRoundDays)
	fmt.Printf("  %d days, so the network until %s, and the merchant until %s\n", rules.SecondRoundDays, answer.Format("02 Jan 15:04"), answer.Add(-disputes.HandOver).Format("02 Jan 15:04"))

	fmt.Println("\nThree cases around the first of April (UTC), and three more:")
	for _, c := range []struct{ reason, at string }{
		{"goods_not_received", "03-31 15:00"}, {"goods_not_received", "04-01 02:00"}, {"goods_not_received", "04-01 15:00"},
		{"processing_error", "03-31 15:00"}, {"processing_error", "04-05 15:00"}, {"duplicate", "04-05 15:00"},
	} {
		now = at(c.at)
		details.Reason = c.reason
		d, err := disputes.Open(details, now)
		check(err)
		fmt.Printf("  %s  %-18s  rules from %s  merchant until %s  network until %s\n", now.Format("02 Jan 15:04"), c.reason, d.RulesFrom(), d.EvidenceDueAt().Format("02 Jan 15:04"), d.AnswerBy().Format("02 Jan 15:04"))
	}

	fmt.Println("\nThe processing error from 31 March reaches us on 2 April. By the rules of 2 April it would be:")
	rules = edition(at("04-02 10:00")).Rules["processing_error"]
	answer = rulebook.Deadline(at("03-31 15:00"), rules.Days)
	fmt.Printf("  %d days, so the network until %s, and the merchant until %s\n", rules.Days, answer.Format("02 Jan 15:04"), answer.Add(-disputes.HandOver).Format("02 Jan 15:04"))

	fmt.Println("\nWhat Check says about an edition with three mistakes:")
	april := map[string]rulebook.Rule{}
	for reason, rule := range rulebook.Network[1].Rules {
		april[reason] = rule
	}
	april["goods_not_recieved"] = april["goods_not_received"]
	delete(april, "goods_not_received")
	april["duplicate"] = rulebook.Rule{Days: 180, Evidence: april["duplicate"].Evidence}
	fmt.Println(rulebook.Book{rulebook.Network[0], {From: time.Date(2027, time.April, 1, 0, 0, 0, 0, time.UTC), Rules: april}}.Check())

	fmt.Println("\nWhat Open says no to:")
	for _, c := range []struct{ reason, at, now string }{
		{"goods_not_recieved", "03-01 09:00", "03-01 09:00"}, {"goods_not_received", "03-01 09:00", "03-09 09:00"}, {"goods_not_received", "03-03 09:00", "03-01 09:00"},
	} {
		details.Reason, details.CaseAt = c.reason, at(c.at)
		_, err := disputes.Open(details, at(c.now))
		if err == nil {
			check(errors.New("Open said yes"))
		}
		fmt.Printf("  %v\n", err)
	}
}

func edition(at time.Time) rulebook.Edition {
	e, ok := rulebook.Network.On(at)
	if !ok {
		log.Fatalf("no rules at %v", at)
	}
	return e
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
