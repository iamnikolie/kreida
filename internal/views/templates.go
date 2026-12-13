package views

import (
	"embed"
	"fmt"
)

//go:embed templates/*.yaml
var templates embed.FS

func Template(name string) (string, error) {
	if !validID(name) {
		return "", fmt.Errorf("invalid template name")
	}
	b, e := templates.ReadFile("templates/" + name + ".yaml")
	if e != nil {
		return "", fmt.Errorf("choose review, plan, compare, report or analytics")
	}
	return string(b), nil
}
