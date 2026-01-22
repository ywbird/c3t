package main

import (
	b64 "encoding/base64"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	lip "github.com/charmbracelet/lipgloss"
	ksuid "github.com/segmentio/ksuid"
)

var (
	colors = []string{
		"1", "2", "3", "8", "4", "5",
	}

	c3tfile = ""
)

type Todo struct {
	from  int
	to    int
	task  string
	done  bool
	color int
}

type model struct {
	textarea  textarea.Model
	is_edit   bool
	editing   string
	cursor    int
	sel_start int
	sel       bool
	todos     map[string]Todo
}

func initialModel(todos map[string]Todo) model {
	ti := textarea.New()
	ti.Placeholder = "Write some task..."
	ti.Focus()

	return model{
		todos:    todos,
		textarea: ti,
	}
}

func (m model) Init() tea.Cmd {
	return textarea.Blink
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {

	content_updated := false

	var cmds []tea.Cmd
	var cmd tea.Cmd

	type todoitem struct {
		uid  string
		todo Todo
	}

	if m.is_edit {
		m.textarea, cmd = m.textarea.Update(msg)
		cmds = append(cmds, cmd)
	}

	todolist := make([]todoitem, 0)
	for u, t := range m.todos {
		todolist = append(todolist, todoitem{u, t})
	}
	sel_idx := slices.IndexFunc(todolist, func(t todoitem) bool {
		return t.todo.from <= m.cursor && m.cursor <= t.todo.to
	})

	switch msg := msg.(type) {

	// Is it a key press?
	case tea.KeyMsg:
		if m.is_edit {
			switch msg.String() {
			case "ctrl+s":
				m.is_edit = !m.is_edit
				old := m.todos[m.editing]
				old.task = m.textarea.Value()
				m.todos[m.editing] = old
				content_updated = true
			case "ctrl+x":
				m.is_edit = !m.is_edit
			}
		}

		if !m.is_edit {
			// Cool, what was the actual key pressed?
			switch msg.String() {

			case "t":
				println(stringify_todos(m.todos))

			case "c":
				if sel_idx != -1 {
					old := m.todos[todolist[sel_idx].uid]
					old.color += 1
					old.color %= len(colors)
					m.todos[todolist[sel_idx].uid] = old
					content_updated = true
				}

			case "x":
				if sel_idx != -1 {
					delete(m.todos, todolist[sel_idx].uid)
					content_updated = true
				}

			case "d":
				if sel_idx != -1 {
					old := m.todos[todolist[sel_idx].uid]
					old.done = !old.done
					m.todos[todolist[sel_idx].uid] = old
					content_updated = true
				}

			case "e":
				if sel_idx != -1 {
					m.is_edit = true
					m.editing = todolist[sel_idx].uid
					m.textarea.SetValue(todolist[sel_idx].todo.task)
					m.textarea.SetCursor(0)
					m.textarea.Focus()
				}

			// These keys should exit the program.
			case "ctrl+c", "q":
				return m, tea.Quit

			// The "up" and "k" keys move the cursor up
			case "up", "k":
				if m.cursor > 5 {
					m.cursor -= 6
				}

			// The "down" and "j" keys move the cursor down
			case "down", "j":
				if m.cursor < 18*6 {
					m.cursor += 6
				}

			case "left", "h":
				if m.cursor > 0 {
					m.cursor -= 1
				}

			// The "down" and "j" keys move the cursor down
			case "right", "l":
				if m.cursor < 18*6-1 {
					m.cursor += 1
				}

			case "v":
				if !m.sel {
					m.sel_start = m.cursor
				}
				m.sel = !m.sel

			case "enter":
				valid := true

				from := min(m.sel_start, m.cursor)
				to := max(m.sel_start, m.cursor)

				for _, t := range m.todos {
					if from <= t.to && t.from <= to {
						valid = false
					}
				}

				if m.sel && valid {
					uid := ksuid.New().String()
					for {
						_, ok := m.todos[uid]

						if !ok {
							break
						}

						uid = ksuid.New().String()
					}

					m.todos[uid] = Todo{
						from: from, to: to,
						done:  false,
						task:  "",
						color: len(m.todos) % len(colors),
					}
				}

				m.sel = false
				content_updated = true
			}
		}

	}

	if content_updated {
		f, err := os.Create(c3tfile)
		if err != nil {
			log.Fatalf("Cannot create or write to todos file `%s`: %s", c3tfile, err.Error())
		}

		f.WriteString(stringify_todos(m.todos))
	}

	// Return the updated model to the Bubble Tea runtime for processing.
	// Note that we're not returning a command.
	return m, tea.Batch(cmds...)
}

func (m model) View() string {
	type todoitem struct {
		uid  string
		todo Todo
	}
	todolist := make([]todoitem, 0)
	for u, t := range m.todos {
		todolist = append(todolist, todoitem{u, t})
	}

	slices.SortFunc(todolist, func(a todoitem, b todoitem) int {
		return a.todo.from - b.todo.from
	})

	sel_idx := slices.IndexFunc(todolist, func(t todoitem) bool {
		return t.todo.from <= m.cursor && m.cursor <= t.todo.to
	})

	todolist_string := ""

	for i, t := range todolist {
		todolist_string += " - ["
		if t.todo.done {
			todolist_string += "x"
		} else {
			todolist_string += " "
		}
		todolist_string += "] "
		from_hour, from_minu := hour_minutes(t.todo.from)
		to_hour, to_minu := hour_minutes(t.todo.to)
		st := lip.NewStyle()
		if sel_idx == i {
			st = st.Background(lip.Color("6")).Foreground(lip.Color("0"))
		}
		todolist_string += st.Render(fmt.Sprintf("[%02d:%02d~%02d:%02d]", from_hour, from_minu, to_hour, to_minu))
		todolist_string += " "
		if m.is_edit && m.editing == t.uid {
			todolist_string += "\n"
			todolist_string += m.textarea.View()
			todolist_string += "\n\t<C-S> - Save / <C-X> - Cancel"
		} else {
			todolist_string += "\n\t  "
			todolist_string +=
				strings.ReplaceAll(t.todo.task, "\n", "\n\t  ")
		}
		todolist_string += "\n"
	}

	leftStyle := lip.NewStyle().
		Width(60).
		Height(20).
		Border(lip.RoundedBorder()).
		BorderForeground(lip.Color("7")).
		Padding(1, 2).
		SetString(todolist_string)

	timetable := make([][]lip.Style, 0)

	for range 19 {
		hour := make([]lip.Style, 0)
		for range 6 {
			hour = append(hour, lip.NewStyle().SetString("  "))
			// if i*6+j == m.cursor {
			// 	line += lip.NewStyle().Background(lip.Color("7")).SetString("  ").Render()
			// } else if m.sel && min(m.sel_start, m.cursor) <= i*6+j && i*6+j < max(m.sel_start, m.cursor) {
			// 	line += lip.NewStyle().Background(lip.Color("3")).SetString("  ").Render()
			// } else {
			// 	line += "  "
			// }
		}
		// // timetables = append(timetables, line)
		// timetables += fmt.Sprintf("%02d:00[%s]\n", i+6, line)
		timetable = append(timetable, hour)
	}

	for _, t := range todolist {
		for i := t.todo.from; i <= t.todo.to; i++ {
			n := timetable[i/6][i%6].Background(lip.Color(colors[t.todo.color]))
			// if i == t.todo.from {
			// 	n = n.SetString("/ ")
			// }
			// if i == t.todo.to {
			// 	n = n.SetString(" /")
			// }
			timetable[i/6][i%6] = n
		}
	}
	if m.sel {
		for i := min(m.sel_start, m.cursor); i <= max(m.sel_start, m.cursor); i++ {
			timetable[i/6][i%6] = timetable[i/6][i%6].Background(lip.Color("6"))
		}
	}
	timetable[m.cursor/6][m.cursor%6] = timetable[m.cursor/6][m.cursor%6].Background(lip.Color("7"))

	hour, minu := hour_minutes(m.cursor)
	if m.sel {
		hour, minu = hour_minutes(min(m.sel_start, m.cursor))
	}
	nhour, nminu := hour_minutes(max(m.sel_start, m.cursor) + 1)

	timetable_string := ""
	for i, h := range timetable {
		timetable_string += fmt.Sprintf("%02d:00", i+6)
		timetable_string += "["
		for _, t := range h {
			timetable_string += t.Render()
		}
		timetable_string += "]\n"
	}
	timetable_string += fmt.Sprintf("======%02d:%02d ~%02d:%02d=", hour, minu, nhour, nminu)

	rightStyle := lip.NewStyle().
		Width(23).
		Height(20).
		Border(lip.RoundedBorder()).
		BorderForeground(lip.Color("7")).
		Padding(0, 2).
		SetString(timetable_string)

	// Join the two panels horizontally
	ui := lip.JoinHorizontal(lip.Top, leftStyle.Render(), rightStyle.Render())
	ui += "\n"

	return ui
}

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal("Cannot fetch user home directory.")
	}

	savepath := filepath.Join(home, ".c3t")

	if _, err := os.Stat(savepath); os.IsNotExist(err) {
		os.Mkdir(savepath, 0755)
	}

	c3tfile = filepath.Join(savepath, time.Now().Format("2006-01-02")+".c3t")

	if _, err := os.Stat(c3tfile); os.IsNotExist(err) {
		f, err := os.Create(c3tfile)
		if err != nil {
			log.Fatal(err)
		}
		f.Close()
	}

	dat, err := ioutil.ReadFile(c3tfile)
	if err != nil {
		log.Fatal(err)
	}
	todos := parse_todos(string(dat))

	p := tea.NewProgram(initialModel(todos))
	if _, err := p.Run(); err != nil {
		fmt.Printf("Alas, there's been an error: %v", err)
		os.Exit(1)
	}
}

func hour_minutes(minutes int) (int, int) {
	return (minutes*10 + 6*60) / 60,
		(minutes*10 + 6*60) % 60
}

func stringify_todos(todos map[string]Todo) string {
	result := ""

	for k, v := range todos {
		result += k + "\n"
		result += fmt.Sprintf("%d", v.from) + "\n"
		result += fmt.Sprintf("%d", v.to) + "\n"
		if v.done {
			result += "1" + "\n"
		} else {
			result += "0" + "\n"
		}
		result += fmt.Sprintf("%d", v.color) + "\n"
		result += b64.StdEncoding.EncodeToString([]byte(v.task)) + "\n"
	}

	return result
}

func parse_todos(src string) map[string]Todo {
	lines := strings.Split(src, "\n")
	todos := make(map[string]Todo)
	uid := ""
	todo := Todo{}

	for i, line := range lines {
		switch i % 6 {
		case 0:
			uid = line
		case 1:
			dat, err := strconv.Atoi(line)
			if err != nil {
				log.Fatalf("Invalid format for todo.from at: %d", i)
			}
			todo.from = dat
		case 2:
			dat, err := strconv.Atoi(line)
			if err != nil {
				log.Fatalf("Invalid format for todo.to at: %d", i)
			}
			todo.to = dat
		case 3:
			switch line {
			case "0":
				todo.done = false
			case "1":
				todo.done = true
			default:
				log.Fatalf("Invalid format for todo.done at: %d", i)
			}
		case 4:
			dat, err := strconv.Atoi(line)
			if err != nil {
				log.Fatalf("Invalid format for todo.color at: %d", i)
			}
			todo.color = dat
		case 5:
			dat, err := b64.URLEncoding.DecodeString(line)
			if err != nil {
				log.Fatalf("Invalid format for todo.task at: %d", i)
			}
			todo.task = string(dat)

			todos[uid] = todo
		}
	}

	return todos
}
