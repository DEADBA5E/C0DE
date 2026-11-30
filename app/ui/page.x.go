// Managed by GoX v0.4.0

//line page.gox:1
package ui

import (
	"context"

	"github.com/DEADBA5E/C0DE/app/tasks"
	"github.com/doors-dev/doors"
	"github.com/doors-dev/gox"
	"neui.dev"
	"neui.dev/nekit"
)

//line page.gox:13
func (a *App) Main() gox.Elem {
	return gox.Elem(func(__c gox.Cursor) (__e error) {
		ctx := __c.Context(); _ = ctx
//line page.gox:15
		if err := neui.Enable(ctx, neui.OptionMessageStorage(a.threads.User("local")), neui.OptionModules(nekit.ModuleAsk())); err != nil {
		doors.Logger(ctx).Error("neui enable", "err", err)
	}

		__e = __c.Raw("<!doctype html>"); if __e != nil { return }
		__e = __c.Init("html"); if __e != nil { return }
		{
//line page.gox:20
			__e = __c.Set("lang", "en"); if __e != nil { return }
			__e = __c.Submit(); if __e != nil { return }
			__e = __c.Init("head"); if __e != nil { return }
			{
				__e = __c.Submit(); if __e != nil { return }
				__e = __c.InitVoid("meta"); if __e != nil { return }
				{
//line page.gox:22
					__e = __c.Set("charset", "utf-8"); if __e != nil { return }
				}
				__e = __c.Submit(); if __e != nil { return }
				__e = __c.InitVoid("meta"); if __e != nil { return }
				{
//line page.gox:23
					__e = __c.Set("name", "viewport"); if __e != nil { return }
//line page.gox:23
					__e = __c.Set("content", "width=device-width, initial-scale=1"); if __e != nil { return }
				}
				__e = __c.Submit(); if __e != nil { return }
				__e = __c.Init("title"); if __e != nil { return }
				{
					__e = __c.Submit(); if __e != nil { return }
					__e = __c.Text("Tasks"); if __e != nil { return }
				}
				__e = __c.Close(); if __e != nil { return }
				__e = __c.Init("style"); if __e != nil { return }
				{
					__e = __c.Submit(); if __e != nil { return }
					__e = __c.Raw("body {\n\t\t\t\t\tmargin: 0;\n\t\t\t\t\tfont: 16px / 1.5 system-ui , sans-serif;\n\t\t\t\t\tbackground: #fafaf9;\n\t\t\t\t\tcolor: #1c1917;\n\t\t\t\t}\n\t\t\t\tmain {\n\t\t\t\t\tmax-width: 36rem;\n\t\t\t\t\tmargin: 3rem auto;\n\t\t\t\t\tpadding: 0 1rem;\n\t\t\t\t}\n\t\t\t\th1 {\n\t\t\t\t\tfont-size: 1.5rem;\n\t\t\t\t\tmargin: 0 0 1rem;\n\t\t\t\t}\n\t\t\t\tform {\n\t\t\t\t\tdisplay: flex;\n\t\t\t\t\tgap: .5rem;\n\t\t\t\t\tmargin-bottom: 1rem;\n\t\t\t\t}\n\t\t\t\tinput[type=\"text\"] {\n\t\t\t\t\tflex: 1;\n\t\t\t\t\tpadding: .5rem .75rem;\n\t\t\t\t\tborder: 1px solid #d6d3d1;\n\t\t\t\t\tborder-radius: .5rem;\n\t\t\t\t\tfont: inherit;\n\t\t\t\t}\n\t\t\t\tbutton {\n\t\t\t\t\tpadding: .5rem .75rem;\n\t\t\t\t\tborder: 1px solid #d6d3d1;\n\t\t\t\t\tborder-radius: .5rem;\n\t\t\t\t\tbackground: #fff;\n\t\t\t\t\tfont: inherit;\n\t\t\t\t\tcursor: pointer;\n\t\t\t\t}\n\t\t\t\tbutton.primary {\n\t\t\t\t\tbackground: #1c1917;\n\t\t\t\t\tcolor: #fff;\n\t\t\t\t\tborder-color: #1c1917;\n\t\t\t\t}\n\t\t\t\tul {\n\t\t\t\t\tlist-style: none;\n\t\t\t\t\tpadding: 0;\n\t\t\t\t\tmargin: 0;\n\t\t\t\t\tbackground: #fff;\n\t\t\t\t\tborder: 1px solid #e7e5e4;\n\t\t\t\t\tborder-radius: .75rem;\n\t\t\t\t}\n\t\t\t\tli {\n\t\t\t\t\tdisplay: flex;\n\t\t\t\t\talign-items: center;\n\t\t\t\t\tgap: .75rem;\n\t\t\t\t\tpadding: .625rem .75rem;\n\t\t\t\t\tborder-top: 1px solid #f5f5f4;\n\t\t\t\t}\n\t\t\t\tli:first-child {\n\t\t\t\t\tborder-top: 0;\n\t\t\t\t}\n\t\t\t\tli span {\n\t\t\t\t\tflex: 1;\n\t\t\t\t}\n\t\t\t\tli.done span {\n\t\t\t\t\tcolor: #a8a29e;\n\t\t\t\t\ttext-decoration: line-through;\n\t\t\t\t}\n\t\t\t\t.check {\n\t\t\t\t\twidth: 1.5rem;\n\t\t\t\t\theight: 1.5rem;\n\t\t\t\t\tpadding: 0;\n\t\t\t\t\tborder-radius: 50%;\n\t\t\t\t}\n\t\t\t\tli.done .check {\n\t\t\t\t\tbackground: #16a34a;\n\t\t\t\t\tborder-color: #16a34a;\n\t\t\t\t\tcolor: #fff;\n\t\t\t\t}\n\t\t\t\t.empty {\n\t\t\t\t\tcolor: #78716c;\n\t\t\t\t\tpadding: 1rem;\n\t\t\t\t}"); if __e != nil { return }
				}
				__e = __c.Close(); if __e != nil { return }
			}
			__e = __c.Close(); if __e != nil { return }
			__e = __c.Init("body"); if __e != nil { return }
			{
				__e = __c.Submit(); if __e != nil { return }
				__e = __c.Init("main"); if __e != nil { return }
				{
					__e = __c.Submit(); if __e != nil { return }
					__e = __c.Init("h1"); if __e != nil { return }
					{
						__e = __c.Submit(); if __e != nil { return }
						__e = __c.Text("Tasks"); if __e != nil { return }
					}
					__e = __c.Close(); if __e != nil { return }
//line page.gox:111
					__e = __c.Any(neui.Tool[tasks.CreateTaskIn, tasks.Task]{
					Name: "add_task",
					Desc: "Add a task to the user's list",
					Handler: a.tasks.Create,
				}); if __e != nil { return }
//line page.gox:116
					__e = __c.Any(neui.Tool[EditTaskIn, tasks.Task]{
					Name: "edit_task",
					Desc: "Rename a task or mark it done or not done",
					Handler: a.edit,
				}); if __e != nil { return }
//line page.gox:121
					__e = __c.Any(neui.Tool[DeleteTaskIn, tasks.Task]{
					Name: "delete_task",
					Desc: "Delete a task; asks the user to confirm first",
					Handler: a.confirmDelete,
				}); if __e != nil { return }
//line page.gox:126
					__e = __c.Any(a.version.Bind(func(int) gox.Elem {
					return a.addTask()
				})); if __e != nil { return }
//line page.gox:129
					__e = __c.Any(a.version.Bind(func(int) gox.Elem {
					return a.taskList()
				})); if __e != nil { return }
				}
				__e = __c.Close(); if __e != nil { return }
//line page.gox:133
				__e = __c.Any(nekit.Chat{Layout: nekit.ChatLayout{Start: nekit.ChatDock}}); if __e != nil { return }
			}
			__e = __c.Close(); if __e != nil { return }
		}
		__e = __c.Close(); if __e != nil { return }
	return })
//line page.gox:136
}

//line page.gox:138
func (a *App) addTask() gox.Elem {
	return gox.Elem(func(__c gox.Cursor) (__e error) {
		ctx := __c.Context(); _ = ctx
		__e = __c.Init("form"); if __e != nil { return }
		{
//line page.gox:140
			__e = __c.Modify(doors.ASubmit[addForm]{
			On: func(ctx context.Context, r doors.RequestForm[addForm]) bool {
				if _, err := a.tasks.Create(ctx, tasks.CreateTaskIn{Title: r.Data().Title}); err != nil {
					doors.Logger(ctx).Info("add task", "err", err)
				}
				return false
			},
		}); if __e != nil { return }
			__e = __c.Submit(); if __e != nil { return }
//line page.gox:148
			__e = (neui.Use{Desc: "title of a new task"}).Proxy(__c, gox.Elem(func(__c gox.Cursor) (__e error) {
				ctx := __c.Context(); _ = ctx
				__e = __c.InitVoid("input"); if __e != nil { return }
				{
//line page.gox:148
					__e = __c.Set("type", "text"); if __e != nil { return }
//line page.gox:148
					__e = __c.Set("name", "title"); if __e != nil { return }
//line page.gox:148
					__e = __c.Set("placeholder", "Add a task"); if __e != nil { return }
//line page.gox:148
					__e = __c.Set("autocomplete", "off"); if __e != nil { return }
					__e = __c.Set("required", true); if __e != nil { return }
//line page.gox:148
					__e = __c.Set("maxlength", tasks.MaxTitle); if __e != nil { return }
//line page.gox:148
					__e = __c.Set("pattern", `.*\S.*`); if __e != nil { return }
				}
				__e = __c.Submit(); if __e != nil { return }
			return })); if __e != nil { return }
//line page.gox:149
			__e = (neui.Use{Desc: "add the task typed in the box"}).Proxy(__c, gox.Elem(func(__c gox.Cursor) (__e error) {
				ctx := __c.Context(); _ = ctx
				__e = __c.Init("button"); if __e != nil { return }
				{
//line page.gox:149
					__e = __c.Set("class", "primary"); if __e != nil { return }
					__e = __c.Submit(); if __e != nil { return }
					__e = __c.Text("Add"); if __e != nil { return }
				}
				__e = __c.Close(); if __e != nil { return }
			return })); if __e != nil { return }
		}
		__e = __c.Close(); if __e != nil { return }
	return })
//line page.gox:151
}

//line page.gox:153
func (a *App) taskList() gox.Elem {
	return gox.Elem(func(__c gox.Cursor) (__e error) {
		ctx := __c.Context(); _ = ctx
//line page.gox:155
		list, err := a.tasks.List(ctx)
	if err != nil {
		return err
	}

//line page.gox:160
		__e = __c.Any(neui.Data{Text: "The user's tasks, in the order shown", Object: list}); if __e != nil { return }
//line page.gox:161
		if len(list) == 0 {
			__e = __c.Init("p"); if __e != nil { return }
			{
//line page.gox:162
				__e = __c.Set("class", "empty"); if __e != nil { return }
				__e = __c.Submit(); if __e != nil { return }
				__e = __c.Text("Nothing to do."); if __e != nil { return }
			}
			__e = __c.Close(); if __e != nil { return }
		} else  {
			__e = __c.Init("ul"); if __e != nil { return }
			{
				__e = __c.Submit(); if __e != nil { return }
//line page.gox:165
				for _, t := range list {
//line page.gox:166
					__e = __c.Any(a.taskItem(t)); if __e != nil { return }
				}
			}
			__e = __c.Close(); if __e != nil { return }
		}
	return })
//line page.gox:170
}

//line page.gox:172
func (a *App) taskItem(t tasks.Task) gox.Elem {
	return gox.Elem(func(__c gox.Cursor) (__e error) {
		ctx := __c.Context(); _ = ctx
//line page.gox:174
		class := ""
	if t.Done {
		class = "done"
	}
	done := !t.Done

		__e = __c.Init("li"); if __e != nil { return }
		{
//line page.gox:180
			__e = __c.Set("class", class); if __e != nil { return }
			__e = __c.Submit(); if __e != nil { return }
//line page.gox:181
			__e = (neui.Use{Desc: "toggle done for task " + t.Title}).Proxy(__c, gox.Elem(func(__c gox.Cursor) (__e error) {
				ctx := __c.Context(); _ = ctx
				__e = __c.Init("button"); if __e != nil { return }
				{
//line page.gox:182
					__e = __c.Modify(doors.AClick{
				On: func(ctx context.Context, _ doors.RequestEvent[doors.PointerEvent]) bool {
					if _, err := a.tasks.Update(ctx, t.ID, tasks.UpdateTaskIn{Done: &done}); err != nil {
						doors.Logger(ctx).Error("toggle task", "err", err)
					}
					return false
				},
			}); if __e != nil { return }
//line page.gox:190
					__e = __c.Set("class", "check"); if __e != nil { return }
//line page.gox:191
					__e = __c.Set("aria-label", "Toggle done"); if __e != nil { return }
					__e = __c.Submit(); if __e != nil { return }
//line page.gox:192
					if t.Done {
						__e = __c.Text(" ✓ "); if __e != nil { return }
					}
				}
				__e = __c.Close(); if __e != nil { return }
			return })); if __e != nil { return }
			__e = __c.Init("span"); if __e != nil { return }
			{
				__e = __c.Submit(); if __e != nil { return }
//line page.gox:196
				__e = __c.Any(t.Title); if __e != nil { return }
			}
			__e = __c.Close(); if __e != nil { return }
			__e = __c.Init("button"); if __e != nil { return }
			{
//line page.gox:198
				__e = __c.Modify(doors.AClick{
				On: func(ctx context.Context, _ doors.RequestEvent[doors.PointerEvent]) bool {
					if _, err := a.tasks.Delete(ctx, t.ID); err != nil {
						doors.Logger(ctx).Error("delete task", "err", err)
					}
					return false
				},
			}); if __e != nil { return }
//line page.gox:206
				__e = __c.Set("aria-label", "Delete"); if __e != nil { return }
				__e = __c.Submit(); if __e != nil { return }
				__e = __c.Text("Delete"); if __e != nil { return }
			}
			__e = __c.Close(); if __e != nil { return }
		}
		__e = __c.Close(); if __e != nil { return }
	return })
//line page.gox:210
}
