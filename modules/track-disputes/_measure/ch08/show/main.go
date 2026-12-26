// Show prints the small transcripts that chapter 8 quotes.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"time"
	"unsafe"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

func main() {
	log.SetFlags(0)
	amounts()
	vanishing()
	lock()
}

func amounts() {
	fmt.Println("-- three amounts of 4250, one below zero, and none")
	for _, a := range []struct {
		minor    int64
		currency string
	}{{4250, "USD"}, {4250, "JPY"}, {4250, "KWD"}, {-5, "USD"}} {
		m, err := money.New(a.minor, a.currency)
		check(err)
		fmt.Println(m)
	}
	var none money.Money
	fmt.Println(none)

	fmt.Println("\n-- what goes wrong, in its own words")
	usd, _ := money.New(4250, "USD")
	jpy, _ := money.New(4250, "JPY")
	_, err := usd.Add(jpy)
	fmt.Println(err)
	_, err = usd.Add(none)
	fmt.Println(err)
	most, _ := money.New(1<<63-1, "USD")
	_, err = most.Add(usd)
	fmt.Println(err)
	_, err = money.New(4250, "BGN")
	fmt.Println(err)
	old, err := money.Restore(4250, "BGN")
	check(err)
	fmt.Println(old)
}

func opened() disputes.Dispute {
	d, err := disputes.Open(disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"},
		time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC))
	check(err)
	return d
}

// vanishing shows what encoding/json and fmt make of a struct whose fields are closed.
func vanishing() {
	fmt.Println("\n-- a dispute, handed to encoding/json by mistake")
	text, err := json.Marshal(opened())
	fmt.Println(string(text), err)

	fmt.Println("\n-- the same dispute, handed to fmt, with evidence")
	d := opened()
	check(d.SendEvidence("signed for by Maria", d.OpenedAt().Add(time.Hour)))
	fmt.Println(d)
}

// lock tries the three ways round the compiler.
func lock() {
	fmt.Println("\n-- reflect can read a closed field")
	d := opened()
	fmt.Println(reflect.ValueOf(d).FieldByName("reason"))

	fmt.Println("\n-- reflect can't write one")
	fmt.Println(caught(func() { reflect.ValueOf(&d).Elem().FieldByName("reason").SetString("because") }))

	fmt.Println("\n-- unsafe can")
	field, _ := reflect.TypeOf(d).FieldByName("reason")
	*(*string)(unsafe.Add(unsafe.Pointer(&d), field.Offset)) = "because"
	fmt.Println(d.Reason())
}

func caught(do func()) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = errors.New(fmt.Sprint(p))
		}
	}()
	do()
	return nil
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
