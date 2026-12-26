/** Small, explicit teaching traces. These are not a Go interpreter.
 * Tests execute each generated program with Go and compare observable results.
 */

/** @typedef {{id: string, name: string, value: string, scope: string}} Binding */
/** @typedef {{line: number|null, note: string, phase: string, bindings: Binding[], output: string[], activeIndex?: number, failed?: boolean, transfer?: string}} Frame */

const binding = (id, name, value, scope = "main") => ({ id, name, value: String(value), scope });
const program = (body) => `package main\n\nimport "fmt"\n\nfunc main() {\n${body}\n}\n`;
const lineOf = (code, text) => code.split("\n").findIndex((line) => line.trim() === text) + 1;
const ready = (note) => /** @type {Frame} */ ({ line: null, note, phase: "Ready · no statements executed", bindings: [], output: [] });

export const FUNDAMENTALS_LESSONS = {
  variables: {
    title: "A variable keeps its name as its value changes",
    question: "Predict the printed total. Does = create a second variable?",
    choices: [{ id: "normal", label: "Declare, assign, add" }],
  },
  scope: {
    title: "Same spelling. One variable or two?",
    question: "Predict the two printed values. Compare := with = inside the inner block.",
    choices: [{ id: "shadow", label: ":= · create an inner variable" }, { id: "assign", label: "= · change the outer variable" }],
  },
  loop: {
    title: "Watch the condition before every trip around the loop",
    question: "Predict the total and the final condition. Does index 3 name an item in this cart?",
    choices: [{ id: "cart", label: "Three-item cart" }, { id: "empty", label: "Empty cart" }, { id: "boundary", label: "Bug: use <= instead of <" }],
  },
  coupon: {
    title: "Follow the arguments in and both results back out",
    question: "Predict which print statement runs. What should the caller do when err is not nil?",
    choices: [{ id: "valid", label: 'Known coupon · "SAVE10"' }, { id: "invalid", label: 'Unknown coupon · "BOGUS"' }, { id: "small", label: "Coupon larger than the cart" }],
  },
};

/** @returns {{code: string, frames: Frame[], prices?: number[]}} */
export function fundamentalsTrace(lesson, choice) {
  const meta = FUNDAMENTALS_LESSONS[lesson];
  if (!meta || !meta.choices.some((option) => option.id === choice)) throw new Error("Unknown fundamentals scenario");
  if (lesson === "variables") {
    const code = program("\tvar total int\n\ttotal = 1499\n\ttotal += 999\n\tfmt.Println(total)");
    const values = (n) => [binding("total", "total", n)];
    return { code, frames: [
      ready("Read the four statements in main. Predict the output, then press Next step."),
      { line: lineOf(code, "var total int"), phase: "Declare", note: "var creates total, of type int. No initial value was supplied, so it starts at 0.", bindings: values(0), output: [], transfer: "declaration → total = 0" },
      { line: lineOf(code, "total = 1499"), phase: "Assign", note: "= replaces the value in the existing total. Its name and type stay the same.", bindings: values(1499), output: [], transfer: "1499 → total" },
      { line: lineOf(code, "total += 999"), phase: "Read, add, assign", note: "For this variable, total += 999 means total = total + 999: read 1499, add 999, store 2498.", bindings: values(2498), output: [], transfer: "1499 + 999 → total = 2498" },
      { line: lineOf(code, "fmt.Println(total)"), phase: "Print", note: "Println reads total and prints 2498. Printing does not change the variable.", bindings: values(2498), output: ["2498"], transfer: "total → output" },
    ] };
  }
  if (lesson === "scope") {
    const shadow = choice === "shadow";
    const statement = `total ${shadow ? ":=" : "="} 5000`;
    const code = program(`\ttotal := 2498\n\t{\n\t\t${statement}\n\t\tfmt.Println("inside:", total)\n\t}\n\tfmt.Println("after:", total)`);
    const outer = (n) => binding("outer", "total", n, "main · outer block");
    const inner = binding("inner", "total", 5000, "inner block");
    const after = shadow ? 2498 : 5000;
    return { code, frames: [
      ready("A block is code between { and }. Watch which total each print can see."),
      { line: lineOf(code, "total := 2498"), phase: "Outer declaration", note: "main has one total, with value 2498.", bindings: [outer(2498)], output: [] },
      { line: lineOf(code, statement), phase: shadow ? "Inner declaration" : "Assignment", note: shadow ? ":= declares another total in the inner block. The outer total still holds 2498, but this name now finds the inner one." : "= finds the existing outer total and assigns 5000. No second variable was created.", bindings: shadow ? [outer(2498), inner] : [outer(5000)], output: [], transfer: shadow ? "5000 → new inner total" : "5000 → existing outer total" },
      { line: lineOf(code, 'fmt.Println("inside:", total)'), phase: "Inside the block", note: "The print inside the block reads 5000 in both versions. The next print reveals the difference.", bindings: shadow ? [outer(2498), inner] : [outer(5000)], output: ["inside: 5000"] },
      { line: lineOf(code, "}"), phase: "Leave the inner block", note: shadow ? "The inner total leaves scope: its name is no longer available. The outer total was never changed." : "The block ends. We changed the outer variable, so it still holds 5000.", bindings: [outer(after)], output: ["inside: 5000"] },
      { line: lineOf(code, 'fmt.Println("after:", total)'), phase: "Back in the outer block", note: `This print reads the outer total: ${after}. Switch the scenario and predict again.`, bindings: [outer(after)], output: ["inside: 5000", `after: ${after}`] },
    ] };
  }
  if (lesson === "loop") {
    const prices = choice === "empty" ? [] : [1499, 999, 1499];
    const operator = choice === "boundary" ? "<=" : "<";
    const condition = `for i := 0; i ${operator} len(prices); i++ {`;
    const code = program(`\tprices := []int{${prices.join(", ")}}\n\tvar total int\n\t${condition}\n\t\ttotal += prices[i]\n\t}\n\tfmt.Println(total)`);
    /** @type {Frame[]} */
    const frames = [ready("The loop has init, condition, body and post. Next step follows one action at a time.")];
    let total = 0;
    const values = (i) => [binding("prices", "prices", `[${prices.join(" ")}]`), binding("total", "total", total), ...(i === null ? [] : [binding("i", "i", i, "for block")])];
    frames.push({ line: lineOf(code, `prices := []int{${prices.join(", ")}}`), phase: "Make the cart", note: `The cart contains ${prices.length} items. Indexes start at 0.`, bindings: [binding("prices", "prices", `[${prices.join(" ")}]`)], output: [] });
    frames.push({ line: lineOf(code, "var total int"), phase: "Zero value", note: "total starts at 0, before the loop.", bindings: values(null), output: [] });
    frames.push({ line: lineOf(code, condition), phase: "Init · once", note: "Create i with value 0. Init runs once, not once per item.", bindings: values(0), output: [] });
    for (let i = 0; i <= prices.length; i++) {
      const enter = operator === "<=" ? i <= prices.length : i < prices.length;
      frames.push({ line: lineOf(code, condition), phase: "Condition", note: `${i} ${operator} ${prices.length} is ${enter}. ${enter ? "Enter the body." : "Skip the body and continue after the loop. i leaves scope."}`, bindings: values(i), output: [], activeIndex: i < prices.length ? i : undefined, transfer: `${i} ${operator} ${prices.length} → ${enter}` });
      if (!enter) break;
      if (i === prices.length) {
        frames.push({ line: lineOf(code, "total += prices[i]"), phase: "Panic · index out of range", note: "The condition let i equal the length. There is no prices[3]. This access panics before any addition or final print.", bindings: values(i), output: [], failed: true, transfer: "prices[3] → no such element" });
        return { code, frames, prices };
      }
      const before = total;
      total += prices[i];
      frames.push({ line: lineOf(code, "total += prices[i]"), phase: "Body", note: `Read prices[${i}] = ${prices[i]}. Add it to total: ${before} + ${prices[i]} = ${total}.`, bindings: values(i), output: [], activeIndex: i, transfer: `prices[${i}] → total = ${total}` });
      frames.push({ line: lineOf(code, condition), phase: "Post · i++", note: `The body finished. Increment i from ${i} to ${i + 1}, then test the condition again.`, bindings: values(i + 1), output: [] });
    }
    frames.push({ line: lineOf(code, "fmt.Println(total)"), phase: "After the loop", note: prices.length ? "The body ran three times. i is out of scope. The final total is 3997." : "0 < 0 was false immediately. The body never ran, and total is still its zero value: 0.", bindings: values(null), output: [String(total)], transfer: "total → output" });
    return { code, frames, prices };
  }
  const total = choice === "small" ? 500 : 3997;
  const coupon = choice === "invalid" ? "BOGUS" : "SAVE10";
  const valid = coupon === "SAVE10";
  const net = Math.max(total - 1000, 0);
  const code = `package main\n\nimport "fmt"\n\nfunc applyCoupon(totalCents int, code string) (int, error) {\n\tif code != "SAVE10" {\n\t\treturn 0, fmt.Errorf("unknown coupon %q", code)\n\t}\n\treturn max(totalCents-1000, 0), nil\n}\n\nfunc main() {\n\tnewTotal, err := applyCoupon(${total}, "${coupon}")\n\tif err != nil {\n\t\tfmt.Println("error:", err)\n\t\treturn\n\t}\n\tfmt.Println("new total:", newTotal)\n}\n`;
  const params = [binding("param-total", "totalCents", total, "applyCoupon"), binding("param-code", "code", `"${coupon}"`, "applyCoupon")];
  const results = [binding("result", "newTotal", valid ? net : 0), binding("error", "err", valid ? "nil" : 'unknown coupon "BOGUS"')];
  return { code, frames: [
    ready("Execution begins in main, even though applyCoupon is written above it. Predict the success or error output."),
    { line: lineOf(code, `newTotal, err := applyCoupon(${total}, "${coupon}")`), phase: "Call · main waits", note: "Evaluate the arguments and call applyCoupon. newTotal and err do not receive values until the call returns.", bindings: [], output: [], transfer: `${total}, "${coupon}" → applyCoupon` },
    { line: lineOf(code, 'if code != "SAVE10" {'), phase: "Inside applyCoupon", note: `Arguments have been copied into the parameters. code != "SAVE10" is ${!valid}.`, bindings: params, output: [], transfer: `"${coupon}" != "SAVE10" → ${!valid}` },
    { line: lineOf(code, valid ? "return max(totalCents-1000, 0), nil" : 'return 0, fmt.Errorf("unknown coupon %q", code)'), phase: "Return two values", note: valid ? `The function returns ${net} and nil. ${choice === "small" ? "max keeps the result at 0 rather than -500." : "nil in the error position means success."}` : "The function returns 0 and an error. Here the 0 is a placeholder, not a valid discounted total.", bindings: params, output: [], transfer: valid ? `(${net}, nil) → caller` : '(0, error) → caller' },
    { line: lineOf(code, `newTotal, err := applyCoupon(${total}, "${coupon}")`), phase: "Caller receives results", note: "First result goes into newTotal, second into err. The function's parameter names are now out of scope.", bindings: results, output: [] },
    { line: lineOf(code, "if err != nil {"), phase: "Check the error", note: valid ? "err != nil is false, so skip the error block and use the total." : "err != nil is true, so enter the error block. Do not use newTotal as a successful result.", bindings: results, output: [], transfer: `err != nil → ${!valid}` },
    { line: lineOf(code, valid ? 'fmt.Println("new total:", newTotal)' : 'fmt.Println("error:", err)'), phase: valid ? "Print the successful result" : "Report the error", note: valid ? "Only the success path prints a new total." : "Only the error message is printed. Next, return exits main before the success print.", bindings: results, output: [valid ? `new total: ${net}` : 'error: unknown coupon "BOGUS"'] },
    ...(!valid ? [{ line: lineOf(code, "return"), phase: "Stop main", note: "return exits main. The success print is never reached.", bindings: results, output: ['error: unknown coupon "BOGUS"'] }] : []),
  ] };
}
