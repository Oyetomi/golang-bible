// Disputesctl lets a person in the disputes team work from a terminal.
//
//	disputesctl open M-4 P-88 4250 USD goods_not_received
//	disputesctl show D-1
//	disputesctl evidence D-1 "courier record: delivered 20 February, signed for"
//	disputesctl accept D-1
//	disputesctl outcome D-1 won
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
  disputesctl open <merchant> <payment> <cents> <currency> <reason>
  disputesctl show <dispute>
  disputesctl evidence <dispute> <text>
  disputesctl accept <dispute>
  disputesctl outcome <dispute> won|lost`)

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
	case command == "open" && len(args) == 5:
		cents, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil {
			return fmt.Errorf("the amount has to be whole cents, such as 4250 for 42.50, and not %q", args[2])
		}
		res, err := client.OpenDisputeWithResponse(ctx, api.NewDispute{
			MerchantID: args[0], PaymentID: args[1], AmountCents: cents, Currency: args[3], Reason: args[4],
		})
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
	}
	return errUsage
}
