package logx

// Tail keeps the end of a log in whole entries: an entry is a line starting one and the lines continuing it, such
// as a stack trace, so an entry is never cut at its start. The entries kept are the last ones whose lines fit in
// the limit; an entry longer than the limit on its own keeps its first lines, which name the error.
type Tail struct {
	maxLines     int
	isEntryStart func(line string) bool
	entries      [][]string
	lines        int
	cut          int
}

func NewTail(maxLines int, isEntryStart func(line string) bool) *Tail {
	return &Tail{maxLines: maxLines, isEntryStart: isEntryStart}
}

// Add takes the next line of the log.
func (t *Tail) Add(line string) {
	if len(t.entries) == 0 || t.isEntryStart(line) {
		t.entries = append(t.entries, []string{line})
	} else {
		last := len(t.entries) - 1
		t.entries[last] = append(t.entries[last], line)
	}
	t.lines++
	for t.lines > t.maxLines && len(t.entries) > 1 {
		t.lines -= len(t.entries[0])
		t.cut += len(t.entries[0])
		t.entries[0] = nil
		t.entries = t.entries[1:]
	}
	if t.lines > t.maxLines {
		entry := t.entries[0]
		t.entries[0] = entry[:len(entry)-1]
		t.lines--
		t.cut++
	}
}

// Lines are the lines kept, in log order.
func (t *Tail) Lines() []string {
	result := make([]string, 0, t.lines)
	for _, entry := range t.entries {
		result = append(result, entry...)
	}
	return result
}

// Cut is the number of lines left out.
func (t *Tail) Cut() int {
	return t.cut
}
