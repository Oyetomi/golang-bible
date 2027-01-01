// Disputesctl lets a person in the disputes team work from a terminal.
//
//	disputesctl open M-4 P-88 4250 USD goods_not_received
//	disputesctl show D-1
//	disputesctl worklist [status] [sort] [limit]
//	disputesctl evidence D-1 "courier record: delivered 20 February, signed for"
//	disputesctl accept D-1
//	disputesctl outcome D-1 won
//	disputesctl second-round D-1 2027-04-02T09:00:00Z
//	disputesctl credit D-1 F-301 2000 USD 3
//
// The time belongs to the card network: it's when the second round was opened there.
// open takes such a time too, as a last argument, when the case is older than today.
//
// The last line gives an early credit. F-301 is finance's number for it, and 3 is the
// version of the dispute that finance looked at.
//
// It knows the service only through the contract, like any other caller. The
// service is on http://localhost:8080 unless DISPUTES_URL says something else. The
// token comes from DISPUTES_TOKEN and not from an argument, because every program
// on a computer can read the arguments of the others.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"meridian/api"
)

func main() {
	url := cmp.Or(os.Getenv("DISPUTES_URL"), "http://localhost:8080")
	if err := run(context.Background(), url, os.Getenv("DISPUTES_TOKEN"), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "disputesctl:", err)
		os.Exit(1)
	}
}

var errUsage = errors.New(`use one of these:
  disputesctl open <merchant> <payment> <cents> <currency> <reason> [<time of the case>]
  disputesctl show <dispute>
  disputesctl worklist [<status>] [<sort>] [<limit>]
  disputesctl evidence <dispute> <text>
  disputesctl accept <dispute>
  disputesctl outcome <dispute> won|lost
  disputesctl second-round <dispute> <time of the round>
  disputesctl credit <dispute> <number> <cents> <currency> [<version you saw>]
  disputesctl letters [<listener>] [<limit>]
  disputesctl send-back <number> | <listener> <limit> [--dry-run]
  disputesctl resend <time>`)

func run(ctx context.Context, url, token string, args []string, out io.Writer) error {
	client, err := api.NewClientWithResponses(url,
		api.WithHTTPClient(&http.Client{Timeout: 10 * time.Second}),
		api.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
			r.Header.Set("Authorization", "Bearer "+token)
			return nil
		}))
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return errUsage
	}
	command, args := args[0], args[1:]
	switch {
	case command == "open" && (len(args) == 5 || len(args) == 6):
		cents, err := parseCents(args[2])
		if err != nil {
			return err
		}
		dispute := api.NewDispute{MerchantID: args[0], PaymentID: args[1], AmountCents: cents, Currency: args[3], Reason: args[4]}
		if len(args) == 6 {
			at, err := parseTime(args[5])
			if err != nil {
				return err
			}
			dispute.CaseOpenedAt = &at
		}
		res, err := client.OpenDisputeWithResponse(ctx, dispute)
		if err != nil {
			return err // no answer came at all
		}
		return report(out, res, res.JSON201)
	case command == "show" && len(args) == 1:
		res, err := client.GetDisputeWithResponse(ctx, args[0])
		if err != nil {
			return err
		}
		return report(out, res, res.JSON200)
	case command == "worklist" && len(args) <= 3:
		var params api.ListDisputesParams
		if len(args) >= 1 {
			params.Status = &args[0]
		}
		if len(args) >= 2 {
			params.Sort = &args[1]
		}
		if len(args) == 3 {
			n, err := strconv.Atoi(args[2])
			if err != nil {
				return fmt.Errorf("the limit has to be a whole number, not %q", args[2])
			}
			params.Limit = &n
		}
		res, err := client.ListDisputesWithResponse(ctx, &params)
		if err != nil {
			return err
		}
		if res.JSON200 == nil {
			return report(out, res, nil)
		}
		for _, it := range res.JSON200.Items {
			fmt.Fprintf(out, "%s  %-14s  %-5s  %s  due %s  credits %d\n",
				it.ID, it.Status, it.MerchantID, formatAmount(it.AmountCents, it.Currency),
				it.EvidenceDueAt.UTC().Format(time.RFC3339), it.EarlyCreditCount)
		}
		if res.JSON200.NextCursor != nil && *res.JSON200.NextCursor != "" {
			fmt.Fprintf(out, "next cursor: %s\n", *res.JSON200.NextCursor)
		}
		return nil
	case command == "evidence" && len(args) == 2:
		res, err := client.SendEvidenceWithResponse(ctx, args[0], api.Evidence{Text: args[1]})
		if err != nil {
			return err
		}
		return report(out, res, res.JSON200)
	case command == "accept" && len(args) == 1:
		res, err := client.AcceptDisputeWithResponse(ctx, args[0])
		if err != nil {
			return err
		}
		return report(out, res, res.JSON200)
	case command == "outcome" && len(args) == 2:
		res, err := client.RecordOutcomeWithResponse(ctx, args[0], api.Outcome{Outcome: args[1]})
		if err != nil {
			return err
		}
		return report(out, res, res.JSON200)
	case command == "second-round" && len(args) == 2:
		at, err := parseTime(args[1])
		if err != nil {
			return err
		}
		res, err := client.OpenSecondRoundWithResponse(ctx, args[0], api.SecondRound{OpenedAt: at})
		if err != nil {
			return err
		}
		return report(out, res, res.JSON200)
	case command == "credit" && (len(args) == 4 || len(args) == 5):
		cents, err := parseCents(args[2])
		if err != nil {
			return err
		}
		credit := api.NewEarlyCredit{ID: args[1], AmountCents: cents, Currency: args[3]}
		if len(args) == 5 {
			seen, err := strconv.ParseInt(args[4], 10, 64)
			if err != nil {
				return fmt.Errorf("the version has to be a number, as show prints it, and not %q", args[4])
			}
			credit.SeenVersion = &seen
		}
		res, err := client.GiveEarlyCreditWithResponse(ctx, args[0], credit)
		if err != nil {
			return err
		}
		return report(out, res, res.JSON200)
	case command == "letters" && len(args) <= 2:
		return runLetters(ctx, natsURLFromEnv(), args, out)
	case command == "send-back" && len(args) >= 1 && len(args) <= 3:
		return runSendBack(ctx, natsURLFromEnv(), args, out)
	case command == "resend" && len(args) == 1:
		return runResend(ctx, os.Getenv("DATABASE_URL"), args[0], out)
	}
	return errUsage
}

func parseCents(text string) (int64, error) {
	cents, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("the amount has to be whole cents, such as 4250 for 42.50, and not %q", text)
	}
	return cents, nil
}

func parseTime(text string) (time.Time, error) {
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, fmt.Errorf("the time has to look like 2027-04-02T09:00:00Z, and not like %q", text)
	}
	return at, nil
}

func formatAmount(minor int64, currency string) string {
	return fmt.Sprintf("%d.%02d %s", minor/100, minor%100, currency)
}
