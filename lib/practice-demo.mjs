// What the runner prints for the first exercise, shown on /practice.
// tests/workshop-assets.test.mts compares it with a real run.

export const START = `First steps · exercise 1 of 13 · Say hello

Finish Welcome so that it greets the customer by name. Save the file, then run the check
and read what it says: the ✗ lines show what your function returned and what was
expected.

Example: Welcome("Ada") returns "Welcome to Meridian, Ada."

  Edit    my-work/basics/01-welcome/welcome.go
  Lesson  https://golangbible.dev/part-1/go-fundamentals
  Check   run`;

export const FAILING = `First steps · exercise 1 of 13 · Say hello

  ✗ the greeting uses the customer's name
      Welcome("Ada") = "Welcome to Meridian.", want "Welcome to Meridian, Ada."  (welcome_test.go:8)
  ✗ a different customer gets their own name
      Welcome("Grace") = "Welcome to Meridian.", want "Welcome to Meridian, Grace."  (welcome_test.go:13)

0 of 2 rules hold.`;

export const PASSING = `First steps · exercise 1 of 13 · Say hello

  ✓ the greeting uses the customer's name
  ✓ a different customer gets their own name

All 2 rules hold.

Before you move on: What did the ✗ line tell you that "it doesn't work" would not have?`;
