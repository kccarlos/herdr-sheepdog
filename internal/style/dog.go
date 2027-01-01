package style

import "strings"

// dog is the logo in 26 by 16 pixels, two to a cell: # fur, c cream, o the
// orange of the headset. Its outer cream is the sticker line, which keeps the
// fur visible on a dark background and disappears on a light one.
var dog = [...]string{
	"...cccc............cccc...",
	"..c####c.oooooooo.c####c..",
	".c#####oo#cccccc#oo#####c.",
	".c####o####cccc####o####c.",
	".c###o#####cccc#####o###c.",
	"..cooo#ccc#cccc#ccc#oooc..",
	"...ooo#c#c#cccc#c#c#ooo...",
	"...ooo#ccc#cccc#ccc#ooo...",
	"...ooo####cccccc####ooo...",
	"....o###ccc####ccc###c....",
	"....oo##cccc##cccc##c.....",
	"....c#ooc#cc##cc#c##c.....",
	".....c##cc##cc##cc##c.....",
	"......c##cccccccc##c......",
	".......cc########cc.......",
	".........cccccccc.........",
}

// dogMinWidth is the narrowest window with room for words beside the dog.
const dogMinWidth = 44

// Dog draws the large dog with lines beside it, the first in bold, and the
// next commands under them. It reports false, and draws nothing,
// where the dog would be a broken picture.
func (o Out) Dog(name, tagline string, next ...string) bool {
	if !o.Styled || !o.Color || !o.UTF8 || o.Width < dogMinWidth {
		return false
	}
	at := len(dog[0]) + 1 // its last column is empty
	beside := []string{o.paint(bold, clean(name))}
	for _, l := range strings.Split(o.block(clean(tagline), at, at, ""), "\n") {
		beside = append(beside, strings.TrimLeft(l, " "))
	}
	if len(next) > 0 && len(beside) < 4 {
		beside = append(beside, "")
	}
	for _, command := range next {
		beside = append(beside, o.arrow()+" "+o.paint(bold, clean(command)))
	}
	first := (len(dog)/2 - len(beside) + 1) / 2
	for y := 0; y < len(dog); y += 2 {
		line := dogRow(dog[y], dog[y+1])
		if i := y/2 - first; i >= 0 && i < len(beside) && beside[i] != "" {
			line += " " + beside[i]
		} else {
			line = strings.TrimRight(line, " ")
		}
		o.put(line + "\n")
	}
	return true
}

// dogColors are fixed 256 colours, the same in every theme.
var dogColors = map[byte]string{'#': "236", 'c': "255", 'o': "214"}

// dogRow is two rows of pixels as one row of half blocks.
func dogRow(top, bottom string) string {
	var b strings.Builder
	last := ""
	for x := range len(top) {
		t, u := dogColors[top[x]], dogColors[bottom[x]]
		code, ch := "", " "
		switch {
		case t == "" && u == "":
		case t == u:
			code = "48;5;" + t
		case u == "":
			code, ch = "38;5;"+t, "▀"
		case t == "":
			code, ch = "38;5;"+u, "▄"
		default:
			code, ch = "38;5;"+t+";48;5;"+u, "▀"
		}
		if code != last {
			if last != "" {
				b.WriteString("\x1b[0m")
			}
			if code != "" {
				b.WriteString("\x1b[" + code + "m")
			}
			last = code
		}
		b.WriteString(ch)
	}
	if last != "" {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}
