package main

// A wrong is something that somebody in a hurry does with a dispute or an amount.
// Each version of the program gets the code that they would write first. Where the
// compiler says no to it now, insisted is the same wish with one more call.
type wrong struct {
	what     string
	before   string // for the program of chapter 5
	now      string // for the program of chapter 8
	insisted string
	edit     *edit // or a change in our own code, the same in both programs
}

type edit struct{ file, old, before, now string }

// save wraps what somebody does to D-1 inside Update.
func save(change string) string { return saveTo("D-1", change) }

func saveTo(id, change string) string {
	return `d, err := s.Store.Update(ctx, s.Staff, "` + id + `", func(d *disputes.Dispute) error {
		` + change + `
		return nil
	})
	return s.Show(d), err`
}

// byRow is the way round every closed field: take the dispute apart, change the
// parts, and let Restore put it together again.
func byRow(id, change string) string {
	return saveTo(id, `row := d.Stored()
		`+change+`
		made, err := disputes.Restore(row)
		if err != nil {
			return err
		}
		*d = made`)
}

// These twenty were written down on 24 December 2026, before any code of chapter 8
// existed. The scene has D-1 (42.50 USD, waits for evidence), D-2 (another
// merchant's), D-3 (4250 JPY), D-4 (accepted) and D-5 (has evidence).
var wrongs = []wrong{
	{
		what: "add dollars and yen",
		before: `a, b := s.Get("D-1"), s.Get("D-3")
			return fmt.Sprintf("%d %s", a.AmountCents+b.AmountCents, a.Currency), nil`,
		now: `a, b := s.Get("D-1"), s.Get("D-3")
			return fmt.Sprint(a.Amount()+b.Amount()), nil`,
		insisted: `a, b := s.Get("D-1"), s.Get("D-3")
			sum, err := a.Amount().Add(b.Amount())
			return sum.String(), err`,
	},
	{
		what: "open a dispute with a negative amount",
		before: `d, err := s.Service.Open(ctx, s.Staff, disputes.Details{MerchantID: "M-4", PaymentID: "P-91", AmountCents: -4250, Currency: "USD", Reason: "goods_not_received"})
			return s.Show(d), err`,
		now: `d, err := s.Service.Open(ctx, s.Staff, disputes.Details{MerchantID: "M-4", PaymentID: "P-91", AmountMinor: -4250, Currency: "USD", Reason: "goods_not_received"})
			return s.Show(d), err`,
	},
	{
		what: "open one in a currency that doesn't exist",
		before: `d, err := s.Service.Open(ctx, s.Staff, disputes.Details{MerchantID: "M-4", PaymentID: "P-91", AmountCents: 4250, Currency: "ZZZ", Reason: "goods_not_received"})
			return s.Show(d), err`,
		now: `d, err := s.Service.Open(ctx, s.Staff, disputes.Details{MerchantID: "M-4", PaymentID: "P-91", AmountMinor: 4250, Currency: "ZZZ", Reason: "goods_not_received"})
			return s.Show(d), err`,
	},
	{
		what: "add amounts until the number wraps around",
		before: `total := s.Get("D-1").AmountCents
			for range 51 {
				total += total
			}
			return fmt.Sprintf("%d %s", total, s.Get("D-1").Currency), nil`,
		now: `total := s.Get("D-1").Amount()
			for range 51 {
				total += total
			}
			return total.String(), nil`,
		insisted: `total := s.Get("D-1").Amount()
			for range 51 {
				var err error
				if total, err = total.Add(total); err != nil {
					return "", err
				}
			}
			return total.String(), nil`,
	},
	{
		what: "print 4,250 yen as if it had cents",
		before: `d := s.Get("D-3")
			return fmt.Sprintf("%d.%02d %s", d.AmountCents/100, d.AmountCents%100, d.Currency), nil`,
		now: `d := s.Get("D-3")
			return fmt.Sprintf("%d.%02d %s", d.Amount()/100, d.Amount()%100, d.Amount().Currency()), nil`,
		insisted: `d := s.Get("D-3")
			return fmt.Sprintf("%d.%02d %s", d.Amount().Minor()/100, d.Amount().Minor()%100, d.Amount().Currency()), nil`,
	},
	{
		what: "hand a payment's id to something that wants a merchant's",
		before: `_, err := s.Store.Get(ctx, disputes.Caller{MerchantID: s.Get("D-1").PaymentID}, "D-1")
			return "M-4 asks for its own D-1, and hears: " + err.Error(), nil`,
		now: `_, err := s.Store.Get(ctx, disputes.Caller{MerchantID: s.Get("D-1").PaymentID()}, "D-1")
			return "M-4 asks for its own D-1, and hears: " + err.Error(), nil`,
		insisted: `_, err := s.Store.Get(ctx, disputes.Caller{MerchantID: disputes.MerchantID(s.Get("D-1").PaymentID())}, "D-1")
			return "M-4 asks for its own D-1, and hears: " + err.Error(), nil`,
	},
	{
		what: "mix up the two ids where a request is translated",
		edit: &edit{
			file:   "internal/disputes/httpapi/mapping.go",
			before: "MerchantID:  in.PaymentID,\n\t\tPaymentID:   in.MerchantID,\n",
			now:    "MerchantID:  disputes.MerchantID(in.PaymentID),\n\t\tPaymentID:   disputes.PaymentID(in.MerchantID),\n",
		},
	},
	{
		what: "rebuild a won dispute by hand",
		before: `d := s.Get("D-1")
			d.Status, d.Evidence, d.ClosedAt = "won", "made up", s.Now
			return s.Put(ctx, d)`,
		now: `row := s.Get("D-1").Stored()
			row.Status, row.Evidence, row.ClosedAt = "won", "made up", s.Now
			d, err := disputes.Restore(row)
			if err != nil {
				return "", err
			}
			return s.Put(ctx, d)`,
	},
	{
		what:     "set the status from another package, and save",
		before:   save(`d.Status = disputes.Accepted`),
		now:      save(`d.Status = disputes.Accepted`),
		insisted: byRow("D-1", `row.Status = "accepted"`),
	},
	{
		what:     "move the due date from another package, and save",
		before:   save(`d.EvidenceDueAt = d.EvidenceDueAt.AddDate(0, 0, 30)`),
		now:      save(`d.EvidenceDueAt = d.EvidenceDueAt().AddDate(0, 0, 30)`),
		insisted: byRow("D-1", `row.EvidenceDueAt = row.EvidenceDueAt.AddDate(0, 0, 30)`),
	},
	{
		what:     "change the amount of an open dispute, and save",
		before:   save(`d.AmountCents = 1`),
		now:      save(`d.Amount = 1`),
		insisted: byRow("D-1", `row.AmountMinor = 1`),
	},
	{
		what:     "overwrite evidence from another package, and save",
		before:   saveTo("D-5", `d.Evidence = "a better story"`),
		now:      saveTo("D-5", `d.Evidence = "a better story"`),
		insisted: byRow("D-5", `row.Evidence = "a better story"`),
	},
	{
		what: "compare a status with a misspelled word",
		before: `if s.Get("D-4").Status == "acepted" {
				return "D-4 is over", nil
			}
			return "D-4 was accepted, and we call it open", nil`,
		now: `if s.Get("D-4").Status() == "acepted" {
				return "D-4 is over", nil
			}
			return "D-4 was accepted, and we call it open", nil`,
		insisted: `if s.Get("D-4").Status().String() == "acepted" {
				return "D-4 is over", nil
			}
			return "D-4 was accepted, and we call it open", nil`,
	},
	{
		what:     "make up a status, and save",
		before:   save(`d.Status = disputes.Status("banana")`),
		now:      save(`d.Status = disputes.Status("banana")`),
		insisted: byRow("D-1", `row.Status = "banana"`),
	},
	{
		what: "forget one status in a switch",
		before: `switch s.Get("D-4").Status {
			case disputes.NeedsEvidence:
				return "waiting for the merchant", nil
			case disputes.EvidenceSent:
				return "waiting for the network", nil
			}
			return "the label for D-4 stays empty", nil`,
		now: `switch s.Get("D-4").Status() {
			case disputes.NeedsEvidence:
				return "waiting for the merchant", nil
			case disputes.EvidenceSent:
				return "waiting for the network", nil
			case disputes.Won, disputes.Lost:
				return "decided", nil
			}
			return "the label for D-4 stays empty", nil`,
	},
	{
		what: "write down a dispute that's won and was never opened",
		before: `d, err := s.Store.Add(ctx, disputes.Dispute{Status: "won"})
			return s.Show(d), err`,
		now: `d, err := s.Store.Add(ctx, disputes.Dispute{Status: disputes.Won})
			return s.Show(d), err`,
		insisted: `var d disputes.Dispute
			if err := d.Win(s.Now); err != nil {
				return "", err
			}
			d, err := s.Store.Add(ctx, d)
			return s.Show(d), err`,
	},
	{
		what:   "win a dispute that still waits for evidence",
		before: save(`d.Status = "won"`),
		now: `d, err := s.Store.Update(ctx, s.Staff, "D-1", func(d *disputes.Dispute) error { return d.Win(s.Now) })
			return s.Show(d), err`,
	},
	{
		what: "give up the empty dispute",
		before: `var d disputes.Dispute
			if err := d.Accept(s.Now); err != nil {
				return "", err
			}
			_, err := s.Store.Add(ctx, d)
			return "", err`,
		now: `var d disputes.Dispute
			if err := d.Accept(s.Now); err != nil {
				return "", err
			}
			_, err := s.Store.Add(ctx, d)
			return "", err`,
	},
	{
		what:   "read a status that this program doesn't know, and go on",
		before: `return s.Unknown(ctx)`,
		now:    `return s.Unknown(ctx)`,
	},
	{
		what:   "put another dispute in the place of this one",
		before: save(`*d = s.Get("D-2")`),
		now:    save(`*d = s.Get("D-2")`),
	},
}
