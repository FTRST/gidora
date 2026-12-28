package avatars

import (
	"fmt"
	"net/url"
	"strconv"
)

// A drawing is one of the fixed pictures: a line drawing on a 24 by 24 grid.
// They are the ones the web app draws for issue types and priorities
// (web/src/ui/AppIcon.vue); their number is their place here, from 1.
type drawing struct{ name, path string }

var (
	// drawings are for projects, issue types and people.
	drawings = []drawing{
		{"task", "M4 4h16v16H4zM8 12l3 3 5-6"},
		{"bug", "M8 9h8v6a4 4 0 0 1-8 0zM9 9V8a3 3 0 0 1 6 0v1M8 12H4M16 12h4M8 16l-3 3M16 16l3 3M8 9L5 6M16 9l3-3"},
		{"bookmark", "M6 4h12v16l-6-5-6 5z"},
		{"star", "M12 3l3 6 6 1-4 5 1 6-6-3-6 3 1-6-4-5 6-1z"},
		{"flag", "M6 21V4h12l-3 4 3 4H6"},
		{"bolt", "M13 3L5 13h6l-1 8 9-11h-6z"},
		{"question", "M4 4h16v13h-8l-4 4v-4H4zM10 8.500a2 2 0 1 1 2 2M12 13.500h.01"},
		{"wrench", "M15 4a5 5 0 0 0-5 7l-6 6 3 3 6-6a5 5 0 0 0 7-5l-3 3-4-1-1-4z"},
		{"document", "M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6"},
		{"search", "M10 4a6 6 0 1 0 0 12a6 6 0 1 0 0-12M15 15l5 5"},
		{"bulb", "M9 17c0-3-3-4-3-8a6 6 0 0 1 12 0c0 4-3 5-3 8zM10 21h4"},
		{"shield", "M12 3l8 3v6c0 5-4 8-8 9-4-1-8-4-8-9V6z"},
		{"subtask", "M4 4h7v7H4zM7.5 11v6H13M13 13h7v7h-7z"},
	}
	// priorityDrawings are the six for priorities, from highest to the blocker.
	priorityDrawings = []drawing{
		{"priority1", "M4 13l8-8 8 8M4 20l8-8 8 8"},
		{"priority2", "M4 16l8-8 8 8"},
		{"priority3", "M5 9h14M5 15h14"},
		{"priority4", "M4 8l8 8 8-8"},
		{"priority5", "M4 4l8 8 8-8M4 11l8 8 8-8"},
		{"priority6", "M12 3l8 9-8 9-8-9z"},
	}
	// tiles are the colours behind the lines, one per drawing in turn. White
	// lines on each of them have a contrast of at least 4.5 to 1.
	tiles = []string{"#0b5cad", "#ae2e24", "#216e4e", "#5e4db2", "#a54800", "#206a83", "#943d73", "#44546f"}
)

// firstUpload is the first ID of an uploaded picture. Lower IDs name drawings.
const firstUpload = 10000

// fallback is the drawing of an owner without a picture of its own choice.
const fallback = 1

// sizes are the names of the sizes in pixels. A request without one gets 128.
var sizes = map[string]int{"xsmall": 16, "small": 24, "medium": 32, "large": 48, "xlarge": 128}

// shown are the sizes that avatarUrls and urls name.
var shown = []string{"xsmall", "small", "medium", "large"}

// drawingsOf returns the drawings of a kind of owner.
func drawingsOf(kind string) []drawing {
	if kind == "priority" {
		return priorityDrawings
	}
	return drawings
}

// svg draws drawing number id of kind at side pixels, or reports false.
func svg(kind string, id int64, side int) ([]byte, bool) {
	all := drawingsOf(kind)
	if id < 1 || id > int64(len(all)) {
		return nil, false
	}
	d := all[id-1]
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 24 24">`+
		`<rect width="24" height="24" rx="4" fill="%s"/>`+
		`<path d="%s" transform="translate(4 4) scale(0.6667)" fill="none" stroke="#ffffff" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/>`+
		`</svg>`, side, side, tiles[(id-1)%int64(len(tiles))], d.path), true
}

// URLs returns where the picture id of an owner of kind is shown, by the size
// in pixels that avatarUrls names: 16x16, 24x24, 32x32 and 48x48.
func URLs(origin, kind string, id int64) map[string]string {
	out := make(map[string]string, len(shown))
	for _, name := range shown {
		px := strconv.Itoa(sizes[name])
		out[px+"x"+px] = origin + "/rest/api/3/universal_avatar/view/type/" + url.PathEscape(kind) +
			"/avatar/" + strconv.FormatInt(id, 10) + "?size=" + name
	}
	return out
}
