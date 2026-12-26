package money

import "strings"

// decimals says how many digits of a currency stand behind the point. A dollar has
// 2, because a cent is a hundredth of it. A yen has none.
//
// This is ISO 4217, list one, as it was published on 17 September 2026:
// https://www.six-group.com/dam/download/financial-information/data-center/iso-currrency/lists/list-one.xml
// Left out are the codes that nobody pays with: funds, metals, units of account
// and the codes for tests. A currency that people have stopped using, such as the
// Bulgarian lev, isn't on the list any more.
var decimals = byCode(map[int]string{
	0: "BIF CLP DJF GNF ISK JPY KMF KRW PYG RWF UGX VND VUV XAF XOF XPF",
	2: `AED AFN ALL AMD AOA ARS AUD AWG AZN BAM BBD BDT BMD BND BOB BRL BSD BTN BWP BYN
		BZD CAD CDF CHF CNY COP CRC CUP CVE CZK DKK DOP DZD EGP ERN ETB EUR FJD FKP GBP
		GEL GHS GIP GMD GTQ GYD HKD HNL HTG HUF IDR ILS INR IRR JMD KES KGS KHR KPW KYD
		KZT LAK LBP LKR LRD LSL MAD MDL MGA MKD MMK MNT MOP MRU MUR MVR MWK MXN MYR MZN
		NAD NGN NIO NOK NPR NZD PAB PEN PGK PHP PKR PLN QAR RON RSD RUB SAR SBD SCR SDG
		SEK SGD SHP SLE SOS SRD SSP STN SVC SYP SZL THB TJS TMT TOP TRY TTD TWD TZS UAH
		USD UYU UZS VED VES WST XCD XCG YER ZAR ZMW ZWG`,
	3: "BHD IQD JOD KWD LYD OMR TND",
})

// byCode turns the short form above into one entry for each currency.
func byCode(groups map[int]string) map[string]int {
	all := map[string]int{}
	for digits, codes := range groups {
		for code := range strings.FieldsSeq(codes) {
			all[code] = digits
		}
	}
	return all
}
