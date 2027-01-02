package style

import "strings"

// Limit is one line of a LimitGroup: what is left, and when it is full again.
type Limit struct {
	Name string
	// Number is "62% left", "" when it is not known any more; Low draws it red.
	Number string
	Low    bool
	Text   string
	// Until: Text goes on with Number's words, so no comma stands between them.
	Until bool
}

// LimitGroup is one program. Aside stands beside its name; Say takes the place
// of the limits.
type LimitGroup struct {
	Name, Aside, Say string
	Limits           []Limit
}

// Limits prints the groups with their numbers in one column, or in a narrow
// window each number below its name.
func (o Out) Limits(groups []LimitGroup) {
	const in = 5
	names, numbers := 0, 0
	for _, g := range groups {
		for _, l := range g.Limits {
			names, numbers = max(names, Cells(clean(l.Name))), max(numbers, Cells(clean(l.Number)))
		}
	}
	at := in + names + 2
	for i, g := range groups {
		if i > 0 {
			o.Gap()
		}
		name, aside := clean(g.Name), clean(g.Aside)
		o.put("  " + o.paint(bold, name))
		switch {
		case aside == "":
		case o.Width < narrow:
			o.put("\n" + strings.Repeat(" ", in) + o.paint(muted, aside))
		default:
			o.put(strings.Repeat(" ", max(2, at-2-Cells(name))) + o.paint(muted, aside))
		}
		o.put("\n")
		if g.Say != "" {
			o.put(strings.Repeat(" ", in) + o.block(clean(g.Say), in, in, "") + "\n")
		}
		for _, l := range g.Limits {
			name, number, text, color := clean(l.Name), clean(l.Number), clean(l.Text), ""
			if l.Low {
				color = red
			}
			o.put(strings.Repeat(" ", in) + name)
			from := at + numbers + 3
			if o.Width < narrow {
				o.put("\n" + strings.Repeat(" ", in) + o.paint(color, number))
				from = in + Cells(number)
				if join := ", "; number != "" && text != "" {
					if l.Until {
						join = " "
					}
					o.put(join)
					from += len(join)
				}
				o.put(o.block(text, from, in, "") + "\n")
				continue
			}
			line := strings.Repeat(" ", at-in-Cells(name)+numbers-Cells(number)) + o.paint(color, number)
			if text != "" {
				line += "   " + o.block(text, from, from, "")
			}
			o.put(line + "\n")
		}
	}
}
