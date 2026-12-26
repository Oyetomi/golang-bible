package same

import "testing"

// The tests in this file are for the changes in changes/. The versions as they
// stand fail them, and changes/ checks that too.

// Change 1: a template can say which dispute reason it is for.
func TestAddField(t *testing.T) {
	each(t, func(c caller) {
		const sent = `{"title":"Delivered","text":"Signed for.","reason":"goods_not_received"}`
		const kept = `{"id":"T-1","title":"Delivered","text":"Signed for.","reason":"goods_not_received"}`
		c.want("POST", "/templates", sent, 201, kept)
		c.want("GET", "/templates/T-1", "", 200, kept)
		c.want("GET", "/templates", "", 200, `[`+kept+`]`)
		c.want("PUT", "/templates/T-1", `{"title":"Delivered","text":"Signed for.","reason":"charged_twice"}`, 200,
			`{"id":"T-1","title":"Delivered","text":"Signed for.","reason":"charged_twice"}`)
	})
}

// Change 2: two templates can't have the same title.
func TestUniqueTitle(t *testing.T) {
	each(t, func(c caller) {
		const taken = `{"code":"title_taken","message":"another template has this title"}`
		c.want("POST", "/templates", `{"title":"Delivered","text":"Signed for."}`, 201, `{"id":"T-1","title":"Delivered","text":"Signed for."}`)
		c.want("POST", "/templates", `{"title":"delivered","text":"Left at the door."}`, 409, taken)
		c.want("POST", "/templates", `{"id":"T-1","title":"Delivered","text":"Left at the door."}`, 409, taken)
		c.want("POST", "/templates", `{"title":"Refunded","text":"Paid back."}`, 201, `{"id":"T-2","title":"Refunded","text":"Paid back."}`)
		c.want("PUT", "/templates/T-2", `{"title":"Delivered","text":"Paid back."}`, 409, taken)
		c.want("GET", "/templates/T-2", "", 200, `{"id":"T-2","title":"Refunded","text":"Paid back."}`)
		// A template may keep its own title.
		c.want("PUT", "/templates/T-1", `{"title":"Delivered","text":"Signed for at the door."}`, 200, `{"id":"T-1","title":"Delivered","text":"Signed for at the door."}`)
	})
}

// Change 3: a text needs the approval of somebody other than its author.
func TestApproval(t *testing.T) {
	each(t, func(c caller) {
		const text = `"title":"Refunded","text":"We paid back [amount].","author":"Ana"`
		c.want("POST", "/templates", `{`+text+`}`, 201, `{"id":"T-1",`+text+`}`)
		c.want("POST", "/templates/T-1/approval", `{"by":"ana"}`, 409,
			`{"code":"own_text","message":"somebody other than the author has to approve a text"}`)
		c.want("GET", "/templates/T-1", "", 200, `{"id":"T-1",`+text+`}`)
		c.want("POST", "/templates/T-1/approval", `{"by":"Ben"}`, 200, `{"id":"T-1",`+text+`,"approved_by":"Ben"}`)
		// Changing the text takes the approval away, and the form can't give one.
		c.want("PUT", "/templates/T-1", `{`+text+`,"approved_by":"Ben"}`, 200, `{"id":"T-1",`+text+`}`)
		c.want("POST", "/templates", `{`+text+`,"approved_by":"Ben"}`, 201, `{"id":"T-2",`+text+`}`)
		c.want("POST", "/templates/T-9/approval", `{"by":"Ben"}`, 404, notFound)
	})
}
