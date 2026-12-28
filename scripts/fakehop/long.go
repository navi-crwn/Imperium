package main

// The longest values people really send (-long): a reason of 160 characters, a user name of 30, a host name of 63 and an
// address of 47, a full IPv6 address. For measuring that no list and no page is wider than the screen.

import "encoding/json"

var long = flagBool("long", false, "make names, reasons, hosts and addresses as long as the apps allow, to measure the lists")

const (
	longReason = "Somebody wrote a perfectly normal reason here: the page copies the shop of a friend, asks for card numbers, and two people already lost money over it this week"
	longHost   = "a-shop-with-a-host-name-that-is-as-long-as-host-names-may-be-63.example.test"
)

func pad(s, with string, n int) string {
	for len(s) < n {
		s += with
	}
	return s[:max(n, 0)]
}

func stretch(v any) any {
	switch x := v.(type) {
	case []any:
		for i := range x {
			x[i] = stretch(x[i])
		}
	case map[string]any:
		_, person := x["username"]
		for k, val := range x {
			s, isText := val.(string)
			if !isText || s == "" {
				x[k] = stretch(val)
				continue
			}
			switch k {
			case "username", "owner", "actor", "reporter":
				x[k] = pad(s, "_with_a_long_user_name", 30)
			case "reason", "note", "warning_reason", "summary", "detail", "message", "error":
				x[k] = longReason
			case "email":
				x[k] = "somebody.with.a.long.name.indeed@mail.example.test"
			case "ip":
				x[k] = "2001:db8:85a3:1111:2222:8a2e:3333:7334"
			case "domain", "host":
				x[k] = longHost
			case "target_url":
				x[k] = "https://" + longHost + "/a/page/deep/inside?with=parameters&and=more"
			case "name", "display_name":
				if person {
					x[k] = "Somebody With Three Given Names And A Long Family Name"
				}
			case "title":
				x[k] = s + " and a title that goes on for as long as somebody felt like typing it into the field"
			}
		}
	}
	return v
}

// lengthen gives back v as it is, or with -long through JSON with every value stretched.
func lengthen(v any) any {
	if !*long {
		return v
	}
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if json.Unmarshal(b, &out) != nil {
		return v
	}
	return stretch(out)
}
