package main

import (
	"github.com/kumo-go/melon/web"
)

func main() {
	web.Router("/abort", &AbortController{})
	web.Run()
}

type AbortController struct {
	web.Controller
}

func (a *AbortController) Get() {
	a.Abort("401")
	// None of the following
	user := a.GetString("user")
	if user != "" {
		a.Ctx.WriteString("hello world")
		return
	}
}
