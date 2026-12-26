# Accuracy audit: disputes-track

Tier-2 (correctness-critical). Design file: `audit/parity/disputes-track.md`. Chapter: `content/track-disputes/01-disputes-business.mdx` (not read; written by someone else).
Mode: REPORT ONLY. No design or content file was edited. Fixes below are **proposed**.
All pages were read on 23 December 2026.

**How to use this file.** Each answer has one sentence that is safe to print. The quote and source sit under it. "Confidence" says how sure we can be, and why.

**One limit.** `mastercard.com` refuses automated downloads (HTTP 403), so nobody here opened the current Mastercard Chargeback Guide (Merchant Edition, 19 May 2026). Mastercard facts rest on Mastercard's own developer documentation, on Adyen, Stripe and Chase documents, and on short excerpts of the guide returned by a search tool. Those excerpts are marked **[excerpt]**. Open the PDF in a browser before printing any Mastercard number as Mastercard's own.

Short names for the main sources:

| Short name | Document | Date | URL |
|---|---|---|---|
| Visa Rules | Visa Core Rules and Visa Product and Service Rules (936 pages) | 24 October 2026 | https://usa.visa.com/dam/VCOM/download/about-visa/visa-rules-public.pdf |
| Visa Guide | Visa Dispute Management Guide for Merchants (112 pages) | October 2026 | https://usa.visa.com/dam/VCOM/global/support-legal/documents/merchants-dispute-management-guidelines.pdf |
| Mastercom docs | Mastercard Developers, "Dispute Resolution Cycle" | undated | https://developer.mastercard.com/mastercom/documentation/dispute-resolution-cycle/ |
| Stripe how | "How disputes work" | undated | https://docs.stripe.com/disputes/how-disputes-work |
| Stripe respond | "Respond to disputes" | undated | https://docs.stripe.com/disputes/responding |
| Stripe arb | "Manage disputes through pre-arbitration and arbitration" | undated | https://docs.stripe.com/disputes/arbitration |
| Adyen flow | "Dispute flow" | page metadata: 12 April 2024 | https://docs.adyen.com/risk-management/understanding-disputes/dispute-process-and-flow |
| Adyen times | "Dispute timeframes" | page metadata: 4 November 2026 | https://docs.adyen.com/risk-management/understanding-disputes/dispute-timeframes |
| Adyen Visa | "Visa chargebacks" | page metadata: 8 October 2019, but the text covers July 2025 changes | https://docs.adyen.com/risk-management/chargeback-guidelines/visa-chargebacks |
| Adyen Mastercard | "Mastercard chargebacks" | page metadata: 8 October 2019 | https://docs.adyen.com/risk-management/chargeback-guidelines/mastercard-chargebacks |
| Braintree | "Chargebacks, Retrievals, and Pre-Arbs" (Asia-Pacific article) | undated; footer 2026 | https://developer.paypal.com/braintree/articles/apac/chargebacks-retrievals-prearbs |
| Chase | Chargeback Reason Code User Guide, REF-CHG-001 (124 pages) | revision 06/2019 | https://merchantservices.chase.com/content/dam/chase/merchant-services/support/us/documents/chargeback-reason-code-user-guide.pdf |

---

## 1. Who the parties are

**Safe sentence:** A cardholder questions a payment with their bank (the issuer), the issuer raises the dispute through the card network, and the network passes it to the merchant's bank or processor (the acquirer), who asks the merchant for evidence.

- Quote: "A dispute happens when a customer (also called the cardholder) questions a transaction and contacts their bank (known as the issuer) to request assistance." And: "the transaction is sent back through the payment network to your bank or processor (the acquirer) for review." (Visa Guide, p. 5)
- Quote: "While Visa administers the dispute framework, disputes are processed through issuers and acquirers." (Visa Guide, p. 12)

| Party | What it does |
|---|---|
| Cardholder | Questions the payment. Never talks to the network. |
| Issuer | Checks the claim, starts the dispute, reads the merchant's answer, and decides whether to accept it. |
| Network | Writes the rules, carries messages and money between the banks, and rules only on cases taken to arbitration. |
| Acquirer or processor | Receives the dispute, takes the money from the merchant, collects evidence, and answers before the network's deadline. |
| Merchant | Accepts the dispute or sends evidence. Has no direct line to the network. |

**Confidence: high.** Visa's own words. The network's limited role is shown again in answers 2 and 12.

---

## 2. The usual sequence

**Safe sentence:** Real networks allow several rounds: the issuer disputes, the acquirer answers, the issuer may push back, and only a case that is still not settled goes to the network for a decision.

**Visa has two flows.** Processors call them allocation and collaboration. Visa's current public documents describe both but do not use those names for them, so credit the names to the processors.

- Quote: "The Allocation flow relates to all fraud and authorization cases." / "The Collaboration flow relates to all consumer disputes and processing errors." (Adyen Visa)

| Step | Visa fraud and authorization ("allocation") | Visa processing errors and consumer disputes ("collaboration") | Mastercard |
|---|---|---|---|
| 1 | Issuer sends a dispute | Issuer sends a dispute | Issuer sends a first chargeback. Mastercom can hold it first while the two sides try to settle ("Collaboration", a different thing from Visa's flow) |
| 2 | Acquirer answers with a **pre-arbitration attempt** | Acquirer answers with a **dispute response** | Acquirer answers with a **second presentment** |
| 3 | Issuer accepts or declines | Issuer may make a **pre-arbitration attempt** | Issuer may file **pre-arbitration** |
| 4 | **Acquirer** may file for arbitration | Acquirer accepts or declines; **issuer** may file for arbitration | Acquirer accepts or declines; **issuer** may file for arbitration |
| 5 | Visa decides | Visa decides | Mastercard decides |

- Source for Visa: Visa Rules, section 11.3.2, Table 11-2, pp. 675-677, and section 11.3.3, Table 11-3, pp. 678-680. Quote, fraud and authorization: "In response to a Dispute, the Acquirer may make a pre-Arbitration attempt". Quote, the others: "The Acquirer may initiate a Dispute Response".
- Source for Mastercard: Mastercom docs, sections "First Chargeback", "Second Presentment" and "Pre-Arbitration and Arbitration Case Filing".
- Same picture from a processor: "**Visa fraud**: Your initial response counts as filing for pre-arbitration." (Stripe arb)

**The main difference:** in Visa's fraud flow the merchant's first answer is already the pre-arbitration step, and the acquirer is the side that must take the case further. In the other two flows that burden is on the issuer.

**Confidence: high** for Visa. **Medium-high** for Mastercard: the order comes from Mastercard, but the guide itself was not opened. Sources differ on one detail. Adyen says Mastercard codes 4808, 4870 and 4871 "go to Scheme Arbitration directly if escalated" with no pre-arbitration. Stripe describes one path for all Mastercard cases.

---

## 3. When money moves

**Safe sentence:** The money goes back to the issuer when the dispute opens; whether it returns while the merchant's answer is being considered depends on the network's flow and on the processor.

| Moment | Between the banks | At the merchant |
|---|---|---|
| Dispute opens | Money goes from acquirer to issuer | The processor debits the merchant, at once (Stripe) or usually a few days after the notice (Adyen) |
| Answer sent, Visa fraud or authorization | **Nothing moves.** The issuer's side keeps the money | Nothing comes back yet |
| Answer sent, other Visa disputes, and Mastercard | Money goes from issuer **back to the acquirer** | Depends on the processor (see answer 4) |
| Issuer accepts the answer in Visa's fraud flow | The issuer reverses the dispute and the money goes back | Merchant is credited |
| Acquirer accepts a pre-arbitration case | Money goes to the issuer again | Merchant is debited again if they had been credited |
| Arbitration | The network debits or credits the banks | Follows the result |

**Is a second presentment a financial message? Yes.**

- Quote: "A second presentment transfers funds from an issuer to an acquirer." and "The chargeback transfers funds from the acquirer to the issuer." (Mastercom docs)
- Visa, processing errors and consumer disputes: "The Acquirer must process a Dispute Financial Response." Fraud and authorization have only two money messages: the dispute, and "Pre-arbitration Acceptance: The Issuer must process a Dispute Financial Reversal". (Visa Rules, section 11.4.2, Tables 11-4 and 11-5, pp. 681-682)
- Adyen on Visa allocation: "if you defend the dispute, the chargeback amount will not be immediately transferred back." On Visa collaboration: "the disputed amount is returned after upload of the defense material." (Adyen Visa)
- Opening: "Stripe debits the disputed amount and any applicable fee from your balance." (Stripe how). "The chargeback debit usually occurs a few days after you receive the NoC." NoC is the notification of chargeback. (Adyen Visa)
- Arbitration: "Visa will debit or credit the Members involved through Visa Resolve Online (VROL), as appropriate." (Visa Rules, section 11.12.4, p. 804)

**Confidence: high.** Visa's table names the message and does not spell out the direction; the direction comes from Adyen's text and from the matching reversal rule. The two Mastercom quotes were read through a page-reading tool, not from a saved file.

**Sources that word it differently.** Stripe's glossary says "The debited funds are held until the dispute is resolved." Braintree says they "are held by the cardholder's bank until a resolution is determined." Both simplify. After a Mastercard second presentment the money is on the acquirer's side.

---

## 4. Two different things called "provisional credit"

### 4a. The merchant's side

**Safe sentence:** Some processors give the merchant the money back as soon as their answer is sent, and take it again if the dispute is lost; others wait for a win, so the timing is the processor's choice and not a network promise to merchants.

- Gives it back early. Quote: "the disputed amount was transferred back to your account. The dispute status will be `Pending` while the issuing bank reviews the material. This stage is not final and a second chargeback can be presented by the issuing bank". (Adyen flow, `CHARGEBACK_REVERSED`)
- Waits. Quote: "**Won**: The card issuer returns the disputed amount to Stripe, and Stripe credits it to your balance." (Stripe how, "Review and initial decision")
- Waits. Quote: "If the bank rules in your favor, the disputed amount will be returned to your net disbursements". (Braintree)

**Confidence: high** that processors differ. **Medium-high** that it is "processor policy": no source says it in those words. We infer it because Adyen and Stripe handle the same networks and do different things.

**Two warnings.**
1. Neither Adyen nor Stripe calls this a provisional credit. In the card business that phrase normally means the *cardholder's* credit (4b). Adyen calls it "Chargeback Reversed".
2. Adyen does it for Mastercard and for Visa collaboration, where the network has already moved the money back to the acquirer. It does not do it for Visa allocation. So it is usually not a loan from the processor's own pocket. A processor that paid earlier than the network would be lending.

### 4b. The cardholder's side (US law)

**Safe sentence, debit cards:** In the United States, Regulation E lets a bank take longer than 10 business days to investigate an error on a debit card or bank account only if it first credits the customer provisionally.

- Quote: "If the financial institution is unable to complete its investigation within 10 business days, the institution may take up to 45 days from receipt of a notice of error to investigate and determine whether an error occurred, provided the institution does the following: (i) Provisionally credits the consumer's account in the amount of the alleged error (including interest where applicable) within 10 business days of receiving the error notice." (12 CFR 1005.11(c)(2)(i))
- Longer limits: 90 days in place of 45 if the transfer "Resulted from a point-of-sale debit card transaction", was not initiated within a state, or was within 30 days of the first deposit; 20 business days in place of 10 for those new accounts. (12 CFR 1005.11(c)(3))
- The bank may hold back up to $50 in some unauthorized-transfer cases. (12 CFR 1005.11(c)(2)(i))
- Source: https://www.ecfr.gov/current/title-12/section-1005.11, text in force on 21 December 2026.

**Safe sentence, credit cards:** Regulation Z does not require a provisional credit for credit cards; it lets the customer hold back payment of the disputed amount while the card company investigates.

- Quote: "The consumer need not pay (and the creditor may not try to collect) any portion of any required payment that the consumer believes is related to the disputed amount". (12 CFR 1026.13(d)(1))
- Quote: "A creditor may temporarily correct the consumer's account in response to a billing error notice, but is not excused from complying with the remaining error resolution procedures". The word is "may". (Official Interpretations, Supplement I to Part 1026, comment 13(c)-1)
- The card company must resolve it "within 2 complete billing cycles (but in no event later than 90 days)". (12 CFR 1026.13(c)(2))
- Source: https://www.ecfr.gov/current/title-12/section-1026.13, text in force on 21 December 2026.

**Confidence: high.** Primary text of both rules.

**Three details that matter for our example.**
- Our reason is `goods_not_received`. Regulation Z lists goods "not delivered to the consumer or the consumer's designee as agreed" as a billing error (1026.13(a)(3)). Regulation E's list of errors (1005.11(a)(1)) does not mention undelivered goods. This is our reading of the text, not legal advice. Do not write that Regulation E forces a credit in a goods-not-received case.
- Network rules can add a duty on top of the law. In the US, Visa requires provisional credit on debit cards "Within 5 business days of notification of an unauthorized Transaction", with exceptions. (Visa Rules, section 4.1.11.1, Table 4-4, p. 216)
- These rules are about the issuer and the cardholder. They say nothing about when Meridian pays the merchant.

---

## 5. Time limits

**Safe sentence:** An issuer usually has 120 days to start a dispute, the acquirer then has about 30 days at Visa and about 45 at Mastercard to answer, and processors give merchants less than that so they have time to send the answer on.

### Starting a dispute

| Rule | Limit | Source |
|---|---|---|
| Visa fraud, condition 10.4 (card-absent) | "120 calendar days from the Transaction Processing Date" | Visa Rules, Table 11-30, p. 712 |
| Visa authorization, conditions 11.1 to 11.3 | "75 calendar days from the Transaction Processing Date" | Visa Rules, Tables 11-39 (p. 719), 11-44 (p. 722), 11-50 (p. 726) |
| Visa goods or services not received, condition 13.1 | 120 days from processing, or 120 days from the last date delivery was expected, "Not to exceed 540 calendar days from the Transaction Processing Date". The issuer must also usually wait 15 days first | Visa Rules, Table 11-93, pp. 755-756 |
| Mastercard | 120 days from the transaction date; up to 540 in some cases | Adyen times. Older guide editions agree on 120 for cardholder disputes **[excerpt]** |
| US law, credit cards | Written notice within 60 days after the first statement showing the error | 12 CFR 1026.13(b)(1) |
| US law, debit cards | Notice within 60 days after the statement showing the error | 12 CFR 1005.11(b)(1)(i) |

The legal 60 days and the network's 120 days are separate limits. Do not merge them.

### Answering, and what merchants get

| Network | Acquirer's limit | Stripe gives | Adyen gives | Chase gave (2019) | Braintree gives |
|---|---|---|---|---|---|
| Visa | "30 calendar days from the Dispute Processing Date" (Tables 11-2 and 11-3, pp. 676, 679; shorter in a few countries) | 7 to 21 days, by network | 9 days for payments processed locally in the US and Canada; 18 days elsewhere | 24 days (collaboration), 18 days (allocation) | No number published. Each case shows a reply-by date |
| Mastercard | 45 calendar days of the chargeback settlement date **[excerpt, older editions]**; Chase says the same | 7 to 21 days, by network | 40 days | 39 days | As above |

- Stripe: "You typically have 7-21 days to respond, depending on the card network." (Stripe respond)
- Adyen: "From 21 July 2025, the response timeframe for disputes opened on payments processed locally in the United States and Canada is 9 days." (Adyen times, note 5)
- Braintree: "Every chargeback, retrieval, or pre-arb has a reply-by date listed in the Control Panel. At 12am on this date you will lose the opportunity to submit evidence." (Braintree)
- Why the gap exists: "The Return by Date is set to give us sufficient time to process the recourse request and represent the chargeback within the 45-day time frame." (Chase, p. 5)

### Later rounds

| Step | Limit | Source |
|---|---|---|
| Visa, each pre-arbitration step | 30 calendar days | Visa Rules, pp. 676-680 |
| Visa, filing for arbitration | 10 calendar days from the pre-arbitration response | Visa Rules, pp. 677, 680 |
| Stripe merchants, pre-arbitration (Visa non-fraud and Mastercard) | 20 days | Stripe arb |
| Stripe merchants, Visa fraud appeal | 7 days | Stripe arb |
| Mastercard acquirer, pre-arbitration answer | 30 calendar days **[excerpt, 2025 edition]** | Mastercard Chargeback Guide |
| Issuer's review after evidence is sent | "Usually 60-75 days" (Stripe how); 60, 45 and 70 days for Visa collaboration, Visa allocation and Mastercard (Adyen times) | as named |

**Confidence: high** for Visa, Stripe and Adyen. **Medium** for Mastercard's own numbers. **Low** for Chase as current practice: use it for the reason behind the gap, not for today's numbers.

**Not explained by any source:** Visa's public rules list no 9-day or shorter limit for the US or Canada, so treat 9 days as Adyen's number.

---

## 6. If the merchant doesn't answer in time

**Safe sentence:** The merchant loses by default, and the money stays with the cardholder's side.

- Quote: "If no response is sent by the deadline, you automatically lose the dispute and can't recover the disputed funds." (Stripe respond)
- The bank-level rule behind it: "If a Member does not respond through Visa Resolve Online (VROL) within the specified timeframe for an action, or accepts responsibility for the Dispute, the Dispute cycle will be considered closed and that Member will be responsible for last amount received by the opposing Member." (Visa Rules, section 11.3.1, p. 675; a footnote mark is left out)
- Quote: "If you or your acquirer misses the response window, the case may be automatically lost even if your evidence is strong." (Visa Guide, p. 7)
- Braintree sets the case to Expired: "The reply-by date to submit evidence has passed and you have forfeited your right to dispute the case". (Braintree)

The rule works both ways. If the *issuer* is late after the merchant's answer, the merchant wins. Adyen: "If they accept the defense, or the issuer response timeframe expires, this is the final stage." (Adyen flow, "Chargeback Reversed")

**Confidence: high.**

---

## 7. Changing evidence after it is sent

**Safe sentence:** At Stripe and Adyen you can prepare and change evidence before you send it, but once it is sent you can't edit it.

- Stripe: "You can send your initial response only once." and "After you send it, you can't edit it or add evidence." (Stripe respond)
- Stripe drafts: "If `false`, evidence is staged on the dispute." The default is `true`, which sends at once. (https://docs.stripe.com/api/disputes/update, `submit`)
- Adyen: "It is no longer possible to change these documents." (Adyen flow, "Information Supplied"). Before that point documents can be deleted and replaced (https://docs.adyen.com/risk-management/disputes-api).
- The network's version: an acquirer must not "Respond more than once to the original Dispute". (Visa Rules, section 11.3.1, p. 674)

**It is once per round, not once for ever.** Stripe on pre-arbitration: "You can submit a final, targeted evidence package to refute their justification within 20 days." At arbitration itself nothing new is allowed: "A Member must not submit documentation or information to Visa that was not previously submitted to the opposing Member." (Visa Rules, section 11.12.1, p. 802)

**Confidence: high.**

---

## 8. Dispute fees

**Safe sentence:** Processors usually charge the merchant a fee for each dispute, and at Stripe (outside Mexico) and Braintree that fee is normally not returned even after a win.

- Stripe, received fee: "Outside Mexico, the fee is generally nonrefundable, unless your Stripe contract states otherwise." (Stripe how, "Dispute fees")
- Stripe, second fee for answering by hand: "Stripe returns this fee if you win." (same table)
- Braintree: "A chargeback fee is applied for all chargebacks, and is non-refundable — regardless of the outcome."
- Adyen: "A chargeback fee is charged for every booked chargeback." So a second chargeback brings a second fee. Adyen's page does not say whether a fee is returned after a win. (https://docs.adyen.com/risk-management/manage-disputes)
- Arbitration costs far more: "Filing and ruling fees can exceed 600 USD per appeal." (Stripe arb)

**Confidence: high** for Stripe and Braintree. **Gap:** Adyen on refunds. Do not print a fee amount; the docs send readers to a price list or their contract.

---

## 9. Kinds of reason

**Safe sentence:** Visa groups dispute reasons into four families: fraud, authorization, processing errors and consumer disputes.

- Quote: "Fraud (Category 10)", "Authorization (Category 11)", "Processing Errors (Category 12)", "Consumer Disputes (Category 13)". (Visa Guide, p. 6)
- "Goods not received" is a consumer dispute: condition 13.1, Merchandise/Services Not Received. (Visa Rules, section 11.11.2, p. 752)

| Family | Mastercard code, as Adyen lists it |
|---|---|
| Fraud | 4837 No Cardholder Authorization; also 4849, 4870, 4871 |
| Authorization | 4808 |
| Processing errors | 4834 Point of Interaction Error |
| Consumer disputes | 4853 Cardholder Dispute (includes goods not received) |

- Source: https://docs.adyen.com/risk-management/understanding-disputes/dispute-reason-codes, page metadata 28 February 2024.
- Processors add their own simpler groups. Stripe: credit not processed, duplicate, fraudulent, general, product not received, product unacceptable, and others. (https://docs.stripe.com/disputes/categories)

**Confidence: high** for Visa. **Medium-high** for the Mastercard codes, which come from Adyen.

**Watch out:** the Visa Guide's heading on p. 55 reads "Condition 13.1 — Invalid Data". That is a slip in Visa's document. The text under it, and the Visa Rules, are about goods not received.

---

## 10. Evidence for "goods not received"

**Safe sentence:** The merchant has to show that the goods arrived, and the strongest single item is proof of delivery with the full delivery address.

- Quote: "proof of delivery that contains the full delivery address (tracking with partial address is not permitted)". (Visa Rules, section 11.11.2.6, Table 11-95, p. 760)
- Quote: a valid proof of delivery should include "The full delivery address, which must match the invoice or purchase agreement" and "Delivery status details from the courier", and can include a signature or a delivery photo. (Visa Guide, p. 56)
- Other accepted answers: a refund the issuer missed, the cardholder no longer disputes the payment, the goods were collected and signed for, or the dispute is invalid. (Table 11-95, p. 760)
- Stripe asks for carrier, tracking number, shipping date, shipping address, shipping document, signature and customer messages. (https://docs.stripe.com/disputes/categories, "Product not received")
- What the *issuer* must supply first: a detailed description of the goods, and a statement that the cardholder tried to resolve it with the merchant. (Table 11-94, p. 757)

**Confidence: high.**

**For D-17:** Acme Coffee's evidence should be a courier's delivery record with the full address. "We posted it" or a bare tracking number would be weak.

---

## 11. Repeated and out-of-order events

**Safe sentence:** Both Stripe and Adyen say the same event can arrive twice, and Stripe says events may arrive in a different order from the one they happened in.

- Stripe, duplicates: "Webhook endpoints might occasionally receive the same event more than once." (https://docs.stripe.com/webhooks, "Handle duplicate events")
- Stripe, order: "Stripe doesn't guarantee the delivery of events in the order that they're generated." (same page, "Event ordering")
- Adyen, duplicates: "In some cases it is possible that you receive the same webhook event twice, so make sure that your system is able to deal with duplicates." (https://docs.adyen.com/development-resources/webhooks/handle-webhook-events, page metadata 15 September 2026)
- Adyen, order: "To ensure you are processing events in the correct chronological order, always check the timestamp." (same page)

**Confidence: high,** with two limits. These pages cover all events, not disputes only; dispute events use the same delivery. Adyen's page does not say outright that order is not guaranteed; it tells you to check.

**Useful contrast for the messaging chapters.** Stripe says: "Don't use `created` to determine event order or whether you've already processed an event. Track event IDs". Adyen says to use the timestamp, and to treat events with the same `eventCode` and `pspReference` as duplicates even when `eventDate` differs. There is no universal rule; each provider's page decides.

---

## 12. What in `disputes-track.md` could mislead

Order: most important first. **Fix** means change the text or a name. **Say so** means keep the simple model and add one honest sentence.

| # | What the design says | Why it could mislead | Suggested correction |
|---|---|---|---|
| 1 **Fix** | network: "it sets the rules and gives rulings"; ruling: "the network's decision: won or lost" | In real life the **issuer** usually decides. The network rules only on cases that reach arbitration. "Stripe forwards your response, but the card issuer decides whether to return the disputed amount." and "Most disputes end with the initial decision." (Stripe how) | Keep "ruling" for our invented network, and say: "In our network, the network itself gives the ruling. In real networks the cardholder's bank normally decides first, and the network rules only if the two sides can't settle." |
| 2 **Fix** | "provisional credit: money Meridian gives the merchant back before the ruling" | The phrase normally means the bank's credit to the **cardholder**, and US law uses it that way (answer 4b). A reader who carries our meaning to work will be misunderstood | Best: rename to `early credit` or `merchant credit`. If the name stays, write "merchant provisional credit" at first use and add: "Banks use the same words for a different thing: money the issuer gives the cardholder while it investigates." |
| 3 **Fix** | `needs_evidence` → `accepted` "when the merchant gives up or the deadline passes" | Two different facts share one state. Missing a deadline is not agreeing. Processors keep them apart: Braintree has Accepted and Expired; Adyen has Accepted and Undefended or Lost. `accepted` can also be misread as "the evidence was accepted" | Add a separate end state for the missed deadline, such as `expired`, or keep one state and store why it closed. State clearly that both mean the merchant loses the money. Chapter 22 needs the difference |
| 4 **Fix** | hold: "disputed money Meridian sets aside from the merchant's balance" | It suggests Meridian still has the money. When a dispute opens the network takes it from Meridian, and Meridian takes it from the merchant (answer 3) | "hold: the amount Meridian takes from the merchant's balance when a dispute opens, because the network has already taken it from Meridian." Chapter 12's ledger needs both movements |
| 5 **Say so** | `evidence_sent` → `won` or `lost`, both final | Real cases have more rounds: pre-arbitration, then arbitration. A win can be undone. Adyen says of its credited stage "This stage is not final". Stripe has `appeal_needs_response` and `appeal_under_review`, and "In rare cases, the card issuer changes the outcome from `lost` to `won`" | "Our network has one round. Real networks have up to two more, and a result can change." If later chapters add rounds, keep room for a move back to "needs evidence" |
| 6 **Say so** | "Evidence is sent once. A second try is refused and changes nothing." | **Correct for one round**, and well supported (answer 7). Two things are missing: drafts can be changed until sending, and a later round can take a new package | "Once sent, evidence can't be changed. That is also how Stripe and Adyen work. They let you save a draft first, and a later round may ask for more." |
| 7 **Say so** | "the network gives Meridian longer, so there is time to pass it on" | **Supported.** Visa 30 days against Adyen's 18 or 9; Chase's guide gives this exact reason (answer 5). But `evidence_sent` means "Meridian has it", not "the network has it". If Meridian is late, the merchant still loses: "If you or your acquirer misses the response window, the case may be automatically lost" (Visa Guide, p. 7) | Keep the sentence. In chapter 11 store the network's own deadline and record when the network accepted the evidence. Stripe draws this line: "**Under review** status means Stripe sent your response" |
| 8 **Fix** | "Evidence is due 7 days after the dispute opens" | Fine as Meridian's rule, and inside Stripe's 7 to 21 days. The risk is the start point. The network counts from its own date, not from when Meridian's database row was made. A late message would give the merchant a date after the network's deadline | Chapter 1 can keep it. When the network arrives (chapter 11), take the start from the network's case date, and never set a due date later than the network's. Real integrations read the deadline from the case: "Use the deadline shown in your dispute." (Stripe how) |
| 9 **Fix** | The word table has no acquirer | A reader won't know what Meridian is. Only issuers and acquirers speak to the network. A processor may be the acquirer or may work through one | Add: "acquirer: the bank or company that takes card payments for merchants and speaks to the network. Meridian plays this part." |
| 10 **Say so** | `POST /disputes/{id}/evidence {text}` | Real evidence is mostly files and named fields, and depends on the reason. For our reason it is proof of delivery with the full address (answer 10) | One sentence in chapter 1: "Real evidence is documents; we start with text to keep the first version small." Make the sample text name a courier, a date and a full address |
| 11 **Say so** | One dispute, one payment, one amount; "won or lost" | A payment can have several disputes. The disputed amount can be part of the payment, and at the processor it can even be higher, for example after currency conversion (Stripe how, "Disputed amount"). Results can be split: "Split decisions may occur" (Visa Rules, section 11.12.3, p. 803) | Don't add a rule that the disputed amount can't exceed the payment, or that a payment has one dispute. Mention split results where money is booked |
| 12 **Say so** | No fee anywhere | Merchants usually pay a fee that a win does not return (answer 8). A ledger chapter without it books too little | Chapter 12: add a fee, or say it is left out |
| 13 **Say so** | "'Case' and 'chargeback' are the network's words" | True of our network. In real life Visa's official word is "dispute" ("the term dispute is used to reflect Visa's official terminology", Visa Guide, p. 2), Mastercard's is "chargeback", and merchants and processors say both | "In our network the words are 'case' and 'chargeback'. Real networks differ: Visa says dispute, Mastercard says chargeback." |
| 14 **Say so** | A dispute starts when the bank takes the money back | Some start earlier, as a question with no money moved. American Express and Discover do this most often (Stripe how, "Inquiries") | One sentence: "Some networks ask a question first and move no money. We skip that step." |
| 15 **Say so** | Chapter 1 is "a Walking Skeleton" with an in-memory store and no database or deployment | Freeman and Pryce's version includes automatic build, **deploy** and end-to-end test (see definitions below). Cockburn's should link the main parts of the system | Say what the skeleton covers (HTTP, rules, a stand-in store, start and stop) and what is still missing (database, network, automatic deployment) |

**Checked and fine:** "Evidence counts only before the due moment. At that moment it's already late" matches Braintree's "At 12am on this date you will lose the opportunity to submit evidence". Rule 5 (credits never exceed the disputed amount) is sound. "Never present one of our numbers as a Visa or Mastercard rule" is right and should stay.

---

## 13. Real, public examples

**A. A missed-deadline case with numbers (best fit for chapters 1 and 22).**
Safe sentence: In 2024 the US Consumer Financial Protection Bureau found that Goldman Sachs, the bank behind Apple Card, had missed a legal deadline on about 167,000 billing-error notices, and ordered it to pay a $45 million penalty and at least $19.8 million to customers.
- Quote: "In response to approximately 167,000 Billing Error Notices, Respondent failed to send either an Acknowledgment Notice or a Resolution Letter within the respective Required Periods." (Consent Order 2024-CFPB-0011, paragraph 23, p. 17, 23 October 2024, https://files.consumerfinance.gov/f/documents/cfpb_goldman-sachs-bank-usa-consent-order_2024-10.pdf)
- Amounts: "an amount not less than $19.8 million" for customers (paragraph 73, p. 35) and "a civil money penalty of $45 million" (paragraph 82). Same order.
- Care: these were the *issuer's* deadlines to cardholders under Regulation Z, not a merchant's evidence deadline. The order was agreed by consent, so write "the CFPB found".
- **Confidence: high.**

**B. A lost message between two companies (best fit for the messaging chapters).**
Safe sentence: Apple was meant to pass Apple Card disputes to Goldman Sachs, but the CFPB found that from June 2020 it failed to do so in tens of thousands of cases, so neither company investigated them.
- Quote: "when tens of thousands of consumers did not complete the additional form, Apple failed to send the disputes to Goldman, and neither Apple nor Goldman investigated these disputes." (Consent Order 2024-CFPB-0012, paragraph 6, p. 3, 23 October 2024, https://files.consumerfinance.gov/f/documents/cfpb_apple-inc-consent-order_2024-10.pdf)
- Care: the CFPB ended the Apple order early, on 22 September 2025. Say so if the example is used. (https://www.consumerfinance.gov/archive/newsroom/cfpb-orders-apple-and-goldman-sachs-to-pay-over-89-million-for-apple-card-failures/)
- **Confidence: high.**

**C. Who pays when a payment is fraudulent.**
Safe sentence: In 2023 merchants carried 49.9 percent of the fraud losses on US debit card payments reported by large banks, up from 38.3 percent in 2011.
- Quote: "In 2023, merchants absorbed 49.9 percent of losses from fraudulent transactions reported by covered issuers, up from 46.9 percent in 2021 and 38.3 percent in 2011." (Federal Reserve Board, 2023 Interchange Fee Revenue report, "Fraud Losses", published December 2025, https://www.federalreserve.gov/paymentsystems/2023-interchange-fee.htm)
- Care: debit and prepaid cards only, large ("covered") issuers only, fraud only. It is not a figure for all disputes. The Fed also assumes acquirers pass every charged-back fraud loss on to merchants (note 20).
- **Confidence: high.**

**D. Evidence has to be true.**
Safe sentence: In 2023 the US Federal Trade Commission and Florida settled with Chargebacks911, a company that fights disputes for merchants, over claims that it sent banks misleading evidence.
- Source: FTC press release, 7 November 2023, https://www.ftc.gov/news-events/news/press-releases/2023/11/ftc-florida-lawsuit-leads-restrictions-chargebacks911-prohibits-deceptive-efforts-stop-consumers . It reports $100,000 in civil penalties and $50,000 in legal costs to Florida.
- Care: these were allegations that were settled. Write "claims", not "proved".
- **Confidence: medium-high.** Read through a page-reading tool.

**E. How many disputes there are.**
Safe sentence: Visa says it processed 106 million disputes worldwide in 2025, 35 percent more than in 2019.
- Quote: "In 2025, Visa processed 106 million disputes globally, a 35% increase since 2019." The footnote gives the source as "VisaNet transaction data 2019-2025". (Visa press release, 1 April 2026, https://corporate.visa.com/en/sites/visa-perspectives/newsroom/dispute-resolution-services.html)
- Care: Visa said this while launching products that handle disputes. The count is still from its own network data. It counts disputes, not lost ones.
- **Confidence: high.**

Mastercard's figures (for example 261 million chargebacks in 2025) are estimates by a research firm, not a count of its own network, so they are left out.

---

## Definitions for the theory section

**Walking skeleton (Cockburn).**
Safe sentence: Alistair Cockburn describes a walking skeleton as "a tiny implementation of the system that performs a small end-to-end function", which should link together the main parts of the architecture even if it does not use the final one.
- Full quote: "A Walking Skeleton is a tiny implementation of the system that performs a small end-to-end function. It need not use the final architecture, but it should link together the main architectural components. The architecture and the functionality can then evolve in parallel."
- Where he published it: his own website, alistair.cockburn.us (that page now returns 404). It is quoted with that address on Ward Cunningham's wiki, mirrored at https://imode.gitlab.io/projects/c2/WalkingSkeleton . It is also "Strategy 3. Walking Skeleton" in chapter 3 of *Crystal Clear: A Human-Powered Methodology for Small Teams* (Addison-Wesley, October 2004), per the publisher's contents list: https://informit.com/store/crystal-clear-a-human-powered-methodology-for-small-9780132800075
- **Confidence: high** that the words are his (two independent sources quote them). **Not confirmed:** that the book uses exactly these words. Cite the website for the quote and the book for the strategy.

**Walking skeleton (Freeman and Pryce).**
Safe sentence: In *Growing Object-Oriented Software, Guided by Tests*, Steve Freeman and Nat Pryce start a project with a walking skeleton, which they define as "an implementation of the thinnest possible slice of real functionality that we can automatically build, deploy and test end-to-end".
- What they add to Cockburn: building, deploying and testing are automatic from the first day.
- Where: chapter 4, "First, Test a Walking Skeleton" (p. 32), and chapter 10, "The Walking Skeleton" (p. 83). Addison-Wesley, copyright 2010. Contents: https://www.informit.com/store/growing-object-oriented-software-guided-by-tests-9780321503626
- **Confidence: medium-high.** The wording comes from a 2012 ACCU conference slide that credits the book (https://accu.org/content/conf2012/Walking_skeleton.pdf). The page itself was not opened. Someone with the book should check the wording on p. 32 before it is printed as a quotation.

**Tracer bullet (Hunt and Thomas).**
Safe sentence: Andrew Hunt and David Thomas use "tracer bullet" for a thin working path through the whole system, built early so you can see how close you are to the target and adjust; unlike a prototype, it is not meant to be thrown away.
- Quote: "we need a skeletally thin system that does next to nothing, but does it from end to end, encompassing areas such as the database, any middleware, the application logic or business rules, and so on." (Hunt and Thomas, "The Art in Computer Programming", September 2001, p. 3, https://ddd.uab.cat/pub/jorconmatpro/2014/lsds/sites/sct.uab.cat.lsds/files/ArtInProgramming.pdf)
- Quote: "Prototypes are designed to be thrown away." (Dave Thomas, Artima interview, April 2003, https://www.artima.com/articles/tracer-bullets-and-prototypes)
- Book: *The Pragmatic Programmer*, first edition 1999; second edition 2019, Topic 12, "Tracer Bullets".
- **Confidence: high** on the idea, from the authors' own words. The book's own sentences were not opened, so don't put quotation marks around a line from the book.

**How they differ, in one line:** both are thin paths through the whole system. A tracer bullet is mainly about aim and feedback; a walking skeleton is mainly about joining up the parts, and in Freeman and Pryce's use the automatic build, deploy and test as well. This comparison is ours, not a quotation.

---

## Tally

- Questions answered: **13**, plus **3** definitions.
- Points raised on the design: **15**. Fix: **6** (#1, #2, #3, #4, #8, #9). Say so: **9**.
- Supported by sources as written: "evidence is sent once" (for one round) and "the network gives Meridian longer".

## Not checked, or not settled

- The current Mastercard Chargeback Guide (19 May 2026) and "Chargebacks Made Simple" were not opened; the site refuses automated downloads. Check these in a browser: 45 days for a second presentment, 30 days for the acquirer's pre-arbitration answer, and which codes skip pre-arbitration.
- How long a Mastercard issuer has to file pre-arbitration. Adyen says 45 days from the date the evidence was uploaded. A 2025 edition of the guide ties 45 days to the *arbitration* filing **[excerpt]**. Do not print a number.
- Adyen: whether a chargeback fee is returned after a win.
- Braintree: the number of days merchants get, and whether evidence can be changed after it is finalized. Its docs don't say.
- US Regulation E and Regulation Z only. Other countries' laws were not looked at.
- Whether the Goldman Sachs order is still in force.
