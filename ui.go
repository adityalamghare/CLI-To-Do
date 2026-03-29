package main

import (
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

type todoApp struct {
	window            fyne.Window
	client            *supabaseClient
	tasks             []task
	activeList        *fyne.Container
	completedList     *fyne.Container
	taskEntry         *widget.Entry
	statusLabel       *widget.Label
	activeEmpty       *widget.Label
	completedEmpty    *widget.Label
	welcomeText       *canvas.Text
	welcomeTrack      *fyne.Container
	welcomeTrackWidth float32
}

func newTodoApp(window fyne.Window, client *supabaseClient) *todoApp {
	return &todoApp{
		window:         window,
		client:         client,
		activeList:     container.NewVBox(),
		completedList:  container.NewVBox(),
		statusLabel:    widget.NewLabel(""),
		activeEmpty:    widget.NewLabel("No active tasks yet."),
		completedEmpty: widget.NewLabel("No completed tasks yet."),
	}
}

func (t *todoApp) build() fyne.CanvasObject {
	t.taskEntry = widget.NewEntry()
	t.taskEntry.SetPlaceHolder("Add a task")
	t.taskEntry.OnSubmitted = func(_ string) {
		t.addTask()
	}

	addButton := widget.NewButton("Add Task", func() {
		t.addTask()
	})

	t.welcomeText = canvas.NewText("Welcome to your Go To-Do list", color.NRGBA{R: 18, G: 67, B: 114, A: 255})
	t.welcomeText.TextSize = 28
	t.welcomeText.TextStyle = fyne.TextStyle{Bold: true}

	t.welcomeTrack = container.NewWithoutLayout(t.welcomeText)
	welcomeArea := container.NewPadded(container.NewStack(
		canvas.NewRectangle(color.NRGBA{R: 236, G: 245, B: 255, A: 255}),
		newTrackClip(t.welcomeTrack, fyne.NewSize(680, 52), t.onWelcomeTrackResized),
	))

	t.statusLabel.Wrapping = fyne.TextWrapWord

	header := container.NewVBox(
		welcomeArea,
		widget.NewLabel("Track what matters, finish it, and reopen anything that needs another pass."),
		container.NewBorder(nil, nil, nil, addButton, t.taskEntry),
		t.statusLabel,
	)

	activeCard := widget.NewCard("To Do", "", container.NewVScroll(t.activeList))
	completedCard := widget.NewCard("Completed", "", container.NewVScroll(t.completedList))

	content := container.NewBorder(
		header,
		nil,
		nil,
		nil,
		container.NewGridWithRows(2, activeCard, completedCard),
	)

	t.loadTasks()
	t.refreshLists()
	t.startWelcomeAnimation()

	return container.NewPadded(content)
}

func (t *todoApp) loadTasks() {
	if t.client == nil {
		t.setStatus("Supabase is not configured. Set SUPABASE_URL and SUPABASE_ANON_KEY.", true)
		return
	}

	tasks, err := t.client.fetchTasks()
	if err != nil {
		t.setStatus("Failed to load tasks from Supabase: "+err.Error(), true)
		return
	}

	t.tasks = tasks
	t.setStatus("", false)
}

func (t *todoApp) addTask() {
	title := strings.TrimSpace(t.taskEntry.Text)
	if title == "" {
		t.setStatus("Enter a task before adding it.", true)
		return
	}
	if t.client == nil {
		t.setStatus("Supabase is not configured. Set SUPABASE_URL and SUPABASE_ANON_KEY.", true)
		return
	}

	created, err := t.client.createTask(title)
	if err != nil {
		t.setStatus("Failed to create task: "+err.Error(), true)
		return
	}

	t.tasks = append(t.tasks, created)
	t.taskEntry.SetText("")
	t.setStatus("", false)
	t.refreshLists()
}

func (t *todoApp) setTaskState(index int, completed bool) {
	if index < 0 || index >= len(t.tasks) {
		return
	}
	if t.client == nil {
		t.setStatus("Supabase is not configured. Set SUPABASE_URL and SUPABASE_ANON_KEY.", true)
		return
	}

	taskID := t.tasks[index].ID
	if err := t.client.updateTaskCompleted(taskID, completed); err != nil {
		t.setStatus("Failed to update task: "+err.Error(), true)
		return
	}

	t.tasks[index].Completed = completed
	t.setStatus("", false)
	t.refreshLists()
}

func (t *todoApp) refreshLists() {
	t.activeList.Objects = nil
	t.completedList.Objects = nil

	activeCount := 0
	completedCount := 0

	for index, item := range t.tasks {
		row := newTaskItem(item.Title, item.Completed, func(idx int) func(bool) {
			return func(done bool) {
				t.setTaskState(idx, done)
			}
		}(index))

		if item.Completed {
			completedCount++
			t.completedList.Add(row)
			continue
		}

		activeCount++
		t.activeList.Add(row)
	}

	if activeCount == 0 {
		t.activeList.Add(t.activeEmpty)
	}
	if completedCount == 0 {
		t.completedList.Add(t.completedEmpty)
	}

	t.activeList.Refresh()
	t.completedList.Refresh()
}

func (t *todoApp) setStatus(message string, isError bool) {
	t.statusLabel.SetText(message)
	if isError {
		t.statusLabel.Importance = widget.DangerImportance
		return
	}
	t.statusLabel.Importance = widget.MediumImportance
}

func (t *todoApp) startWelcomeAnimation() {
	go func() {
		ticker := time.NewTicker(16 * time.Millisecond)
		defer ticker.Stop()

		x := t.welcomeTrackWidth
		speed := float32(2.4)

		for range ticker.C {
			width := t.welcomeTrackWidth
			textWidth := t.welcomeText.MinSize().Width
			if width <= 0 {
				continue
			}

			x -= speed
			if x+textWidth < 0 {
				x = width
			}

			nextPos := fyne.NewPos(x, 10)
			fyne.Do(func() {
				t.welcomeText.Move(nextPos)
				t.welcomeText.Refresh()
			})
		}
	}()
}

func (t *todoApp) onWelcomeTrackResized(size fyne.Size) {
	t.welcomeTrackWidth = size.Width
	t.welcomeText.Move(fyne.NewPos(size.Width, 10))
	t.welcomeText.Refresh()
}

type taskItem struct {
	widget.BaseWidget
	title    string
	done     bool
	onToggle func(bool)
	check    *widget.Check
	label    *canvas.Text
	strike   *canvas.Line
}

func newTaskItem(title string, done bool, onToggle func(bool)) *taskItem {
	labelColor := color.NRGBA{R: 40, G: 40, B: 40, A: 255}
	if done {
		labelColor = color.NRGBA{R: 120, G: 120, B: 120, A: 255}
	}

	item := &taskItem{
		title:    title,
		done:     done,
		onToggle: onToggle,
		label:    canvas.NewText(title, labelColor),
		strike:   canvas.NewLine(color.NRGBA{R: 120, G: 120, B: 120, A: 255}),
	}

	item.label.TextSize = 16
	item.strike.StrokeWidth = 2

	item.check = widget.NewCheck("", nil)
	item.check.SetChecked(done)
	item.check.OnChanged = func(checked bool) {
		if item.onToggle != nil {
			item.onToggle(checked)
		}
	}

	item.ExtendBaseWidget(item)
	return item
}

func (t *taskItem) CreateRenderer() fyne.WidgetRenderer {
	return &taskItemRenderer{
		item:    t,
		objects: []fyne.CanvasObject{t.check, t.label, t.strike},
	}
}

type taskItemRenderer struct {
	item    *taskItem
	objects []fyne.CanvasObject
}

func (r *taskItemRenderer) Layout(size fyne.Size) {
	padding := float32(12)
	checkSize := r.item.check.MinSize()
	labelSize := r.item.label.MinSize()

	r.item.check.Move(fyne.NewPos(0, (size.Height-checkSize.Height)/2))
	r.item.check.Resize(checkSize)

	textX := checkSize.Width + padding
	textY := (size.Height - labelSize.Height) / 2
	r.item.label.Move(fyne.NewPos(textX, textY))

	if !r.item.done {
		r.item.strike.Hide()
		return
	}

	r.item.strike.Show()
	y := textY + (labelSize.Height / 2)
	r.item.strike.Position1 = fyne.NewPos(textX, y)
	r.item.strike.Position2 = fyne.NewPos(size.Width-padding, y)
	r.item.strike.Refresh()
}

func (r *taskItemRenderer) MinSize() fyne.Size {
	checkSize := r.item.check.MinSize()
	labelSize := r.item.label.MinSize()
	return fyne.NewSize(checkSize.Width+labelSize.Width+24, maxFloat32(checkSize.Height, labelSize.Height)+12)
}

func (r *taskItemRenderer) Refresh() {
	r.item.label.Text = r.item.title
	if r.item.done {
		r.item.label.Color = color.NRGBA{R: 120, G: 120, B: 120, A: 255}
	} else {
		r.item.label.Color = color.NRGBA{R: 40, G: 40, B: 40, A: 255}
	}
	r.item.label.Refresh()
	canvas.Refresh(r.item)
}

func (r *taskItemRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

func (r *taskItemRenderer) Destroy() {}

func (r *taskItemRenderer) BackgroundColor() color.Color {
	return color.Transparent
}

type trackClip struct {
	widget.BaseWidget
	content   fyne.CanvasObject
	minSize   fyne.Size
	onResized func(fyne.Size)
}

func newTrackClip(content fyne.CanvasObject, minSize fyne.Size, onResized func(fyne.Size)) *trackClip {
	clip := &trackClip{
		content:   content,
		minSize:   minSize,
		onResized: onResized,
	}
	clip.ExtendBaseWidget(clip)
	return clip
}

func (c *trackClip) CreateRenderer() fyne.WidgetRenderer {
	return &trackClipRenderer{
		clip:    c,
		objects: []fyne.CanvasObject{c.content},
	}
}

type trackClipRenderer struct {
	clip    *trackClip
	objects []fyne.CanvasObject
}

func (r *trackClipRenderer) Layout(size fyne.Size) {
	r.clip.content.Resize(size)
	if r.clip.onResized != nil {
		r.clip.onResized(size)
	}
}

func (r *trackClipRenderer) MinSize() fyne.Size {
	return r.clip.minSize
}

func (r *trackClipRenderer) Refresh() {
	canvas.Refresh(r.clip.content)
}

func (r *trackClipRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

func (r *trackClipRenderer) Destroy() {}

func (r *trackClipRenderer) BackgroundColor() color.Color {
	return color.Transparent
}

func maxFloat32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
